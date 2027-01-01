package main

import (
	"errors"
	"regexp"
)

type reaction struct{ Action, Emoji string }

var emojiName = regexp.MustCompile("^[a-zA-Z0-9_+:-]{1,100}$")

func (in input) react(r reaction) error {
	name := map[string]string{"like": "thumbsup", "love": "heart", "laugh": "joy", "wow": "open_mouth", "sad": "cry", "angry": "angry", "eyes": "eyes", "done": "white_check_mark"}[r.Emoji]
	if !in.Bot.AllowReactions || name == "" || (r.Action != "add" && r.Action != "remove") || !timestamp.MatchString(in.Event.MessageID) || in.Event.ChatID != in.ChatID {
		return errors.New("invalid Slack reaction")
	}
	_, err := in.Bot.slack("channel", "message", "react", r.Action, "--channel", in.ChatID, "--ts", in.Event.MessageID, "--emoji", name)
	return err
}
