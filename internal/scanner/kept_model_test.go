package scanner

import (
	"strings"
	"testing"
)

// Anthropic's Covered Models keep prompts for 30 days by default (support.claude.com, article 15425695, read 2026-12-29).
func TestKeptModels(t *testing.T) {
	const sdk = "import anthropic\nc = anthropic.Anthropic()\nr = c.messages.create(model=\"%\", max_tokens=9, messages=m)\n"
	for _, c := range []struct {
		name, src string
		want      bool
	}{
		{"opus 5.6", strings.Replace(sdk, "%", "claude-opus-5-6", 1), true},
		{"fable 5.2", strings.Replace(sdk, "%", "claude-fable-5-2", 1), true},
		{"opus 5.5", strings.Replace(sdk, "%", "claude-opus-5-5", 1), false},
		{"sonnet 5.6", strings.Replace(sdk, "%", "claude-sonnet-5-6", 1), false},
		{"bedrock", "import boto3\nb = boto3.client(\"bedrock-runtime\")\nr = b.converse(modelId=\"us.anthropic.claude-opus-5-6\", messages=m)\n", true},
		{"openrouter", "from openai import OpenAI\nc = OpenAI(base_url=\"https://openrouter.ai/api/v1\")\nr = c.chat.completions.create(model=\"anthropic/claude-opus-5.6\", messages=m)\n", true},
		{"only a name", "NAMES = [\"claude-opus-5-6\"]\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{"app/x.py": c.src})
			got := false
			for _, p := range inv.Providers {
				got = got || contains(p.Flags, "model-kept-30d")
			}
			if got != c.want {
				t.Errorf("flag = %v, want %v: %+v", got, c.want, inv.Providers)
			}
		})
	}
	old, _ := scanTree(t, map[string]string{"app/x.py": strings.Replace(sdk, "%", "claude-opus-5-5", 1)})
	cur, _ := scanTree(t, map[string]string{"app/x.py": strings.Replace(sdk, "%", "claude-opus-5-6", 1)})
	for _, c := range []struct {
		a, b *Inventory
		want bool
	}{{old, cur, true}, {cur, old, false}} {
		var b strings.Builder
		if err := WriteChanges(&b, c.a, c.b, Diff(c.a, c.b)); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(b.String(), "about 30 days"); got != c.want {
			t.Errorf("30-day note = %v, want %v:\n%s", got, c.want, b.String())
		}
	}
}
