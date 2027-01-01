package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// community/slack owns Slack API requests, token selection and file URL validation.
// An installed app's token is bridged into a single-use bot-only login file.
func (b config) slack(args ...string) ([]byte, error) {
	file := b.TokenFile
	if b.Token != "" {
		if file != "" {
			return nil, errors.New("choose token or tokenFile")
		}
		f, e := os.CreateTemp("", "aux4-slack-login-*.json")
		if e != nil {
			return nil, errors.New("cannot create temporary Slack login")
		}
		file = f.Name()
		defer os.Remove(file)
		e = json.NewEncoder(f).Encode(object{"botToken": b.Token})
		if f.Close() != nil || e != nil {
			return nil, errors.New("cannot prepare temporary Slack login")
		}
	}
	if file == "" {
		return nil, errors.New("Slack bot credentials required")
	}
	timeout := 60 * time.Second
	if len(args) > 0 && (args[0] == "user" || (len(args) > 2 && args[2] == "replies")) {
		timeout = 6 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	args = append(args, "--as", "bot", "--tokenFile", file)
	cmd := exec.CommandContext(ctx, "aux4", append([]string{"slack"}, args...)...)
	cmd.Stdin = strings.NewReader("")
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "SLACK_CONFIG_TOKEN", "SLACK_SIGNING_SECRET", "SLACK_BOT_TOKEN", "SLACK_USER_TOKEN", "SLACK_CLIENT_SECRET":
			continue
		}
		cmd.Env = append(cmd.Env, entry)
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.New("community/slack command failed")
	}
	return out, nil
}

var (
	code    = regexp.MustCompile("(?s)\x60\x60\x60.*?\x60\x60\x60|\x60[^\x60\\n]+\x60")
	bold    = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	strike  = regexp.MustCompile(`~~([^~\n]+)~~`)
	heading = regexp.MustCompile(`(?m)^#{1,6}[ \t]+(.+)$`)
	link    = regexp.MustCompile(`\[([^\]\n|]+)\]\((https?://[^\s|()<>]+)\)`)
	escape  = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
)

func format(s string) string {
	convert := func(text string) string {
		text = bold.ReplaceAllString(escape.Replace(text), "*$1*")
		text = strike.ReplaceAllString(text, "~$1~")
		text = heading.ReplaceAllString(text, "*$1*")
		return link.ReplaceAllString(text, "<$2|$1>")
	}
	var out strings.Builder
	pos := 0
	for _, m := range code.FindAllStringIndex(s, -1) {
		out.WriteString(convert(s[pos:m[0]]))
		out.WriteString(escape.Replace(s[m[0]:m[1]]))
		pos = m[1]
	}
	out.WriteString(convert(s[pos:]))
	return out.String()
}

// Verbatim blocks prevent the community/slack package and Slack itself from resolving
// ordinary @names and #words in an agent's answer into notifications.
func (in input) send() (object, error) {
	if !channelID.MatchString(in.ChatID) || !allowed(in.Bot.AllowedChannels, in.ChatID) {
		return nil, errors.New("invalid or disallowed Slack destination")
	}
	if in.ThreadID != "" && !timestamp.MatchString(in.ThreadID) {
		return nil, errors.New("invalid Slack thread timestamp")
	}
	if r := in.Formatted.Reaction; r != nil {
		if err := in.react(*r); err != nil && in.Text == "" && len(in.Formatted.Files) == 0 {
			in.Text = "I couldn't react to this message. Check the Slack app's reaction permission."
		}
		if in.Text == "" && len(in.Formatted.Files) == 0 {
			return object{"ok": true}, nil
		}
	}
	if len(in.Files) == 0 {
		in.Files = in.Formatted.Files
	}
	if len(in.Files) > 0 {
		result, err := in.upload()
		if err == nil || len(in.Formatted.Files) == 0 {
			return result, err
		}
		in.Text = "I could not attach the file. Check the bot’s file permissions and try again."
	}
	if strings.TrimSpace(in.Text) == "" {
		return nil, errors.New("empty Slack message")
	}
	text := []rune(in.Text)
	if len(text) > 150000 {
		return nil, errors.New("Slack reply exceeds 50 blocks")
	}
	var blocks []object
	for len(text) > 0 {
		n := min(len(text), 3000)
		blocks = append(blocks, object{"type": "section", "text": object{"type": "mrkdwn", "verbatim": true, "text": string(text[:n])}})
		text = text[n:]
	}
	raw, _ := json.Marshal(blocks)
	if len(raw) > 120000 {
		return nil, errors.New("Slack reply exceeds command argument limit")
	}
	args := []string{"channel", "message", "post", "--channel", in.ChatID, "--blocks", string(raw)}
	if in.ThreadID != "" {
		args = append(args, "--thread", in.ThreadID)
	}
	out, err := in.Bot.slack(args...)
	if err != nil {
		return nil, err
	}
	var response struct {
		OK bool
		Ts string
	}
	if json.Unmarshal(out, &response) != nil || !response.OK {
		return nil, errors.New("community/slack did not confirm delivery")
	}
	return object{"ok": true, "ts": response.Ts}, nil
}

var extPattern = regexp.MustCompile(`^\.[A-Za-z0-9]{1,12}$`)

func (in input) download() (object, error) {
	if !fileID.MatchString(in.File.ID) || in.TmpDir == "" {
		return nil, errors.New("Slack file ID and temporary directory required")
	}
	if err := os.MkdirAll(in.TmpDir, 0700); err != nil {
		return nil, errors.New("cannot create attachment directory")
	}
	ext := filepath.Ext(in.File.Name)
	if !extPattern.MatchString(ext) {
		ext = ""
	}
	f, e := os.CreateTemp(in.TmpDir, "slack-*"+ext)
	if e != nil {
		return nil, errors.New("cannot create attachment")
	}
	path := f.Name()
	f.Close()
	if _, e = in.Bot.slack("file", "download", in.File.ID, "--output", path); e != nil {
		os.Remove(path)
		return nil, e
	}
	return object{"path": path}, nil
}
