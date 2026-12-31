package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func signed(body string, now time.Time) input {
	stamp := fmt.Sprint(now.Unix())
	mac := hmac.New(sha256.New, []byte("fixture"))
	fmt.Fprintf(mac, "v0:%s:%s", stamp, body)
	return input{Bot: config{SigningSecret: "fixture"}, Method: "POST", RawBody: body, Headers: map[string]string{"x-slack-request-timestamp": stamp, "X-Slack-Signature": fmt.Sprintf("v0=%x", mac.Sum(nil))}}
}
func TestVerify(t *testing.T) {
	now := time.Now()
	in := signed(`{"type":"url_verification", "challenge":"hello"}`, now)
	if in.verify(now)["challengeResponse"] != "hello" {
		t.Fatal("handshake")
	}
	for _, delta := range []time.Duration{-301, 301} {
		if in.verify(now.Add(delta * time.Second))["valid"] != false {
			t.Fatal("timestamp")
		}
	}
	in.RawBody += " "
	if in.verify(now)["valid"] != false {
		t.Fatal("tampered body")
	}
}
func TestParse(t *testing.T) {
	in := input{Bot: config{TeamID: "T1", AppID: "A1", AllowedUsers: []string{"U1"}, AllowedChannels: []string{"D1", "C1"}, BotUserID: "U2"}}
	body := `{"type":"event_callback","team_id":"T1","api_app_id":"A1","event_id":"Ev1","event":{"type":"message","channel":"D1","channel_type":"im","user":"U1","text":"hey","thread_ts":"123.456"}}`
	in.RawBody = body
	if got := in.events(); len(got) != 1 || got[0]["threadId"] != "123.456" || got[0]["key"] != "Ev1" {
		t.Fatal(got)
	}
	for from, to := range map[string]string{"T1": "T2", "A1": "A2", "U1": "U3", "D1": "D2", "im": "channel", "Ev1": "", "123.456": "invalid", `"text"`: `"bot_id":"B1","text"`, `"user"`: `"subtype":"message_changed","user"`} {
		in.RawBody = strings.Replace(body, from, to, 1)
		if len(in.events()) != 0 {
			t.Errorf("accepted %s", to)
		}
	}
	in.RawBody = strings.NewReplacer("message", "app_mention", "D1", "C1", "hey", "<@U2> hi", "thread_ts", "ts").Replace(body)
	if got := in.events(); len(got) != 1 || got[0]["text"] != "hi" || got[0]["threadId"] != "123.456" {
		t.Fatal(got)
	}
	in.RawBody = strings.Replace(body, `"text":"hey"`, `"files":[{"id":"F1"},{"id":"../bad"}]`, 1)
	if got := in.events(); len(got) != 1 || len(got[0]["files"].([]attachment)) != 1 {
		t.Fatal(got)
	}
}
func TestFormat(t *testing.T) {
	if got := format("**hi** <!here> [link](https://example.org) `**code**`"); got != "*hi* &lt;!here&gt; <https://example.org|link> `**code**`" {
		t.Fatal(got)
	}
}
func TestCredentials(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.json")
	if err := os.WriteFile(path, []byte(`{"workspace":"T1","appId":"A1","installationToken":"fake","signingSecret":"secret"}`), 0600); err != nil {
		t.Fatal(err)
	}
	b := config{CredentialsFile: path}
	if b.load() != nil || b.Token != "fake" || b.TeamID != "T1" || b.AppID != "A1" || b.SigningSecret != "secret" {
		t.Fatal("installation")
	}
	b = config{CredentialsFile: path, TeamID: "T2"}
	if b.load() == nil {
		t.Fatal("accepted wrong workspace")
	}
}
func TestCommunitySlack(t *testing.T) {
	if os.Getenv("BOT_SLACK_INTEGRATION") != "1" {
		t.Skip("requires community/slack")
	}
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer xoxb-fixture" {
			t.Error("wrong token")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/chat.postMessage":
			var p struct {
				Channel string
				Thread  string `json:"thread_ts"`
				Blocks  []struct {
					Text struct {
						Text     string
						Verbatim bool
					}
				}
			}
			p.Channel, p.Thread = r.FormValue("channel"), r.FormValue("thread_ts")
			if err := json.Unmarshal([]byte(r.FormValue("blocks")), &p.Blocks); err != nil {
				t.Error(err)
			}
			if p.Channel != "D1" || p.Thread != "123.456" || len(p.Blocks) != 1 || !p.Blocks[0].Text.Verbatim || p.Blocks[0].Text.Text != "Hello @test 🌎" {
				t.Errorf("post %+v", p)
			}
			fmt.Fprint(w, `{"ok":true,"ts":"124.123"}`)
		case "/api/files.info":
			fmt.Fprintf(w, `{"ok":true,"file":{"id":"F1","url_private_download":"http://%s/file"}}`, r.Host)
		case "/file":
			fmt.Fprint(w, "content")
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	t.Setenv("SLACK_API_URL", server.URL+"/api")
	in := input{Bot: config{Token: "xoxb-fixture"}, ChatID: "D1", ThreadID: "123.456", Text: "Hello @test 🌎", File: attachment{ID: "F1", Name: "../../escape.txt"}, TmpDir: t.TempDir()}
	if got, err := in.send(); err != nil || got["ts"] != "124.123" {
		t.Error(got, err)
	}
	got, err := in.download()
	if err != nil {
		t.Fatal(err)
	}
	path := got["path"].(string)
	if data, err := os.ReadFile(path); err != nil || string(data) != "content" || filepath.Dir(path) != in.TmpDir {
		t.Fatal("file content or path")
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, "aux4-slack-login-*")); len(matches) > 0 {
		t.Fatal("login leaked")
	}
}
