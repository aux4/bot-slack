package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestFileSafety(t *testing.T) {
	in := input{Bot: config{AllowFileReplies: true}, Markdown: "Here\n```file:test.csv\nx,y\n1,2\n```"}
	out := in.formattedReply()
	if out["text"] != "Here" || out["files"].([]replyFile)[0].Content != "x,y\n1,2\n" {
		t.Fatal(out)
	}
	in.Markdown = "```file:../../etc/passwd\ntest\n```"
	if in.formattedReply()["files"] != nil {
		t.Fatal("path accepted")
	}
	in.ChatID = "D1"
	in.Files = []replyFile{{"../name.txt", "bad"}}
	if _, e := in.send(); e == nil {
		t.Fatal("path accepted")
	}
}
func TestContextIntegration(t *testing.T) {
	if os.Getenv("BOT_SLACK_INTEGRATION") != "1" {
		t.Skip("requires community/slack")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/users.info":
			if r.FormValue("user") == "U2" {
				fmt.Fprint(w, `{"ok":true,"user":{"id":"U2","profile":{"display_name":"Robin"}}}`)
				return
			}
			fmt.Fprint(w, `{"ok":true,"user":{"id":"U1","profile":{"display_name":"Jess","email":"private"}}}`)
		case "/api/conversations.replies":
			if r.FormValue("ts") != "123.111" || (r.FormValue("channel") != "D1" && r.FormValue("channel") != "C1") {
				t.Error("thread mismatch")
			}
			fmt.Fprint(w, `{"ok":true,"messages":[{"ts":"123.111","user":"U1","text":"parent"},{"ts":"123.222","thread_ts":"123.111","user":"U2","text":"forbidden"},{"ts":"123.333","thread_ts":"123.111","user":"U3","bot_id":"B3","text":"earlier answer"},{"ts":"123.444","thread_ts":"123.111","user":"U1","text":"current"}]}`)
		case "/api/files.getUploadURLExternal":
			fmt.Fprintf(w, `{"ok":true,"upload_url":"http://%s/upload","file_id":"F123"}`, r.Host)
		case "/upload":
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), "sample") {
				t.Error("payload missing")
			}
			fmt.Fprint(w, "OK")
		case "/api/files.completeUploadExternal":
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), "123.111") || !strings.Contains(string(raw), "D1") {
				t.Errorf("wrong destination %s", raw)
			}
			fmt.Fprint(w, `{"ok":true,"files":[{"id":"F123"}]}`)
		default:
			t.Error(r.URL.Path)
			http.Error(w, "unhandled", 404)
		}
	}))
	defer server.Close()
	t.Setenv("SLACK_API_URL", server.URL+"/api")
	in := input{Bot: config{IncludeContext: true, Token: "xoxb-fixture", AllowedUsers: []string{"U1"}, BotUserID: "U3"}, RawBody: `{"type":"event_callback","team_id":"T1","api_app_id":"A1","event_id":"Ev1","event":{"type":"message","user":"U1","channel_type":"im","channel":"D1","text":"current","ts":"123.444","thread_ts":"123.111"}}`}
	data, _ := json.Marshal(in.events())
	s := string(data)
	if !strings.Contains(s, "Jess") || !strings.Contains(s, "parent") || !strings.Contains(s, "earlier answer") || strings.Contains(s, "private") || strings.Contains(s, "forbidden") || strings.Count(s, "current") != 1 {
		t.Error(s)
	}
	in.RawBody = strings.NewReplacer(`"type":"message"`, `"type":"app_mention"`, `"channel":"D1"`, `"channel":"C1"`).Replace(in.RawBody)
	data, _ = json.Marshal(in.events())
	if !strings.Contains(string(data), "Robin (U2)") || !strings.Contains(string(data), "Jess (U1)") {
		t.Errorf("missing channel participants %s", data)
	}
	in.RawBody = strings.Replace(in.RawBody, `"user":"U1"`, `"user":"U2"`, 1)
	if len(in.events()) != 0 {
		t.Error("quoted participant must not be able to trigger a reply")
	}
	in.ChatID = "D1"
	in.ThreadID = "123.111"
	in.Text = "Summary"
	in.Files = []replyFile{{"test.txt", "sample"}}
	if _, e := in.send(); e != nil {
		t.Error(e)
	}
}

func TestReactionFilters(t *testing.T) {
	in := input{Bot: config{AllowReactions: true, BotUserID: "U3", AllowedUsers: []string{"U1"}}, RawBody: `{"type":"event_callback","team_id":"T1","api_app_id":"A1","event_id":"Ev2","event":{"type":"reaction_removed","user":"U1","item_user":"U3","reaction":"thumbsup","item":{"type":"message","channel":"D1","ts":"123.456"}}}`}
	events := in.events()
	if len(events) != 1 || events[0]["reaction"].(object)["action"] != "remove" {
		t.Fatal(events)
	}
	for _, user := range []string{"U3", "U2"} {
		other := in
		other.RawBody = strings.Replace(in.RawBody, "U1", user, 1)
		if len(other.events()) != 0 {
			t.Fatal("unexpected actor")
		}
	}
	in.Bot.BotUserID = "U4"
	if len(in.events()) != 0 {
		t.Fatal("wrong target")
	}
}

func TestReactionIntegration(t *testing.T) {
	if os.Getenv("BOT_SLACK_INTEGRATION") != "1" {
		t.Skip("requires community/slack")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("channel") != "D1" || r.FormValue("timestamp") != "123.456" || r.FormValue("name") != "thumbsup" || !strings.HasPrefix(r.URL.Path, "/api/reactions.") {
			t.Error("unexpected reaction request", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer server.Close()
	t.Setenv("SLACK_API_URL", server.URL+"/api")
	in := input{Bot: config{AllowReactions: true, Token: "xoxb-fixture"}, ChatID: "D1"}
	in.Event.ChatID = "D1"
	in.Event.MessageID = "123.456"
	for _, op := range []string{"add", "remove"} {
		if err := in.react(reaction{Action: op, Emoji: "like"}); err != nil {
			t.Fatal(err)
		}
	}
}
