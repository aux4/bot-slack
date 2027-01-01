package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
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

func (b config) threadContext(channel, root, current string) object {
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
		} else if m.Bot != "" || !userID.MatchString(author) || !allowed(b.AllowedUsers, author) {
			continue
		}
		chars := []rune(m.Text)
		prior = append(prior, object{"author": author, "text": string(chars[:min(len(chars), 1200)])})
	}
	if len(prior) > 10 {
		prior = append(prior[:1], prior[len(prior)-9:]...)
		response.More = true
	}
	return object{"messages": prior, "partial": response.More}
}
