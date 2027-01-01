package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"unicode"
)

type member struct {
	ID, Name string
	RealName string `json:"real_name"`
	Profile  struct {
		Display string `json:"display_name"`
		Real    string `json:"real_name"`
	}
}

func (b config) sender(team, id string) object {
	label := id
	data, err := b.slack("user", "info", "--user", id)
	if err == nil {
		var r struct{ User member }
		if json.Unmarshal(data, &r) == nil {
			u := r.User
			if u.ID == "" {
				_ = json.Unmarshal(data, &u)
			}
			if u.ID == id {
				for _, name := range []string{u.Profile.Display, u.Profile.Real, u.RealName, u.Name} {
					name = strings.TrimSpace(strings.Map(func(r rune) rune {
						if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
							return ' '
						}
						return r
					}, name))
					if name != "" {
						chars := []rune(name)
						label = string(chars[:min(120, len(chars))]) + " (" + id + ")"
						break
					}
				}
			}
		}
	}
	return object{"displayName": label, "id": fmt.Sprintf("%x", sha256.Sum256([]byte("slack:"+team+":"+id)))}
}

type message struct {
	Text, User, Ts, Subtype string
	Thread                  string `json:"thread_ts"`
	Bot                     string `json:"bot_id"`
}

func (b config) threadContext(team, channel, root, current, senderID string, sender object) object {
	data, err := b.slack("channel", "message", "replies", "--channel", channel, "--ts", root)
	var response struct {
		OK       bool
		Messages []message
		More     bool `json:"has_more"`
	}
	if err != nil || json.Unmarshal(data, &response) != nil || !response.OK {
		return object{"unavailable": true}
	}
	var prior []object
	for _, m := range response.Messages {
		if !timestamp.MatchString(m.Ts) || m.Ts >= current || (m.Ts != root && m.Thread != root) || m.Text == "" || (m.Subtype != "" && m.Subtype != "file_share" && m.Subtype != "bot_message") {
			continue
		}
		author := m.User
		if b.BotUserID != "" && author == b.BotUserID {
			author = "assistant"
		} else if m.Bot != "" || !userID.MatchString(author) || (channel[0] == 'D' && !allowed(b.AllowedUsers, author)) {
			continue
		}
		chars := []rune(m.Text)
		prior = append(prior, object{"author": author, "text": string(chars[:min(len(chars), 1200)])})
	}
	if len(prior) > 10 {
		prior = append(prior[:1], prior[len(prior)-9:]...)
		response.More = true
	}
	// The triggering user was already authorized. A different member's
	// message in this same thread is quoted context only, never a new request.
	names := map[string]any{senderID: sender["displayName"]}
	var pending []string
	for _, item := range prior {
		id := item["author"].(string)
		if _, found := names[id]; found || id == "assistant" {
			continue
		}
		names[id] = id
		pending = append(pending, id)
	}
	results := make([]object, len(pending))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 3)
	for i, id := range pending {
		slots <- struct{}{}
		wg.Add(1)
		go func() { defer wg.Done(); defer func() { <-slots }(); results[i] = b.sender(team, id) }()
	}
	wg.Wait()
	for i, id := range pending {
		names[id] = results[i]["displayName"]
	}
	for _, item := range prior {
		id := item["author"].(string)
		if id == "assistant" {
			item["botUserId"] = b.BotUserID
			continue
		}
		item["displayName"] = names[id]
	}
	return object{"messages": prior, "partial": response.More}
}
