package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSlackSettings(t *testing.T) {
	raw, err := os.ReadFile("package/config.spec.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Cloud struct {
			BotProviders []struct {
				Channel string
				Modes   []struct{ Action string }
				Fields  []struct{ Key, Kind string }
				Webhook struct {
					Command, Preset, PayloadFormat string
					Async                          bool
				}
			}
		}
	}
	if err = json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	if len(spec.Cloud.BotProviders) != 1 {
		t.Fatal("expected one Slack section")
	}
	p := spec.Cloud.BotProviders[0]
	if p.Channel != "slack" || len(p.Modes) != 2 || p.Modes[0].Action != "create" || p.Modes[1].Action != "connect" {
		t.Fatal("Slack setup modes")
	}
	h := p.Webhook
	if h.Command != "cloud-bot slack" || h.Preset != "slack" || !h.Async || h.PayloadFormat != "envelope" {
		t.Fatal("invalid signed Slack route")
	}
	fields := map[string]string{}
	for _, field := range p.Fields {
		fields[field.Key] = field.Kind
	}
	for _, key := range []string{"clientSecret", "signingSecret", "configurationToken"} {
		if fields[key] != "password" {
			t.Errorf("%s must be masked", key)
		}
	}
	if fields["businessId"] != "" || fields["accountId"] != "" || fields["agent"] != "" {
		t.Fatal("other provider or host field in Slack settings")
	}
}
