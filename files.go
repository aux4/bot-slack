package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type replyFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

var filename = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,94}\.[a-zA-Z0-9]{1,12}$`)
var fileBlock = regexp.MustCompile("(?ms)^```file:([a-zA-Z0-9_.-]+)\\r?\\n(.*?)^```[ \\t]*\\r?$")

// Only inline generated data can be uploaded. A model never chooses a local path.
func (in input) formattedReply() object {
	if !in.Bot.AllowFileReplies {
		return object{"text": format(in.Markdown)}
	}
	var files []replyFile
	text := fileBlock.ReplaceAllStringFunc(in.Markdown, func(block string) string {
		parts := fileBlock.FindStringSubmatch(block)
		if !filename.MatchString(parts[1]) || len(files) >= 5 || strings.TrimSpace(parts[2]) == "" {
			return block
		}
		files = append(files, replyFile{parts[1], parts[2]})
		return ""
	})
	if len(files) == 0 {
		return object{"text": format(text)}
	}
	if strings.TrimSpace(text) == "" {
		text = "Attached."
	}
	return object{"files": files, "text": format(strings.TrimSpace(text))}
}

func (in input) upload() (object, error) {
	if len(in.Files) > 5 {
		return nil, errors.New("too many Slack attachments")
	}
	dir, err := os.MkdirTemp("", "slack-reply-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	args := []string{"file", "upload", "--channel", in.ChatID}
	if in.ThreadID != "" {
		args = append(args, "--thread", in.ThreadID)
	}
	if strings.TrimSpace(in.Text) != "" {
		comment := strings.NewReplacer("@", "＠", "#", "＃").Replace(in.Text)
		if len(comment) > 12000 {
			return nil, errors.New("Slack file comment too long")
		}
		args = append(args, "--comment", comment)
	}
	total := 0
	for _, file := range in.Files {
		total += len(file.Content)
		if !filename.MatchString(file.Name) || file.Content == "" || total > 1<<20 {
			return nil, errors.New("invalid inline Slack file")
		}
		path := filepath.Join(dir, file.Name)
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return nil, errors.New("invalid or duplicate Slack file name")
		}
		_, e = f.WriteString(file.Content)
		if f.Close() != nil || e != nil {
			return nil, errors.New("cannot write Slack file")
		}
		args = append(args, "--file", path)
	}
	data, err := in.Bot.slack(args...)
	if err != nil {
		return nil, err
	}
	var response struct {
		OK    bool
		Files []struct{ ID string }
	}
	if json.Unmarshal(data, &response) != nil || !response.OK || len(response.Files) != len(in.Files) {
		return nil, errors.New("Slack did not confirm file delivery")
	}
	return object{"ok": true, "files": response.Files}, nil
}
