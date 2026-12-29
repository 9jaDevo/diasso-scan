package scanner

import "testing"

func TestMentionsVendor(t *testing.T) {
	for text, want := range map[string]bool{
		"from openai import OpenAI":                                 true,
		"import google.genai.types":                                 true,
		"import x from '@anthropic-ai/sdk/resources'":               true,
		"url = `https://bedrock-runtime.us-east-1.amazonaws.com/x`": true,
		"base: http://localhost:11434/api":                          true,
		"os.getenv('GROQ_API_KEY')":                                 true,
		"class PGVector:":                                           true,
		"we work together on a local cursor":                        false,
		"import './app.js'; fetch('https://api.example.com/v1')":    false,
		"from acme.sdk import run":                                  false,
	} {
		if got := MentionsVendor(text, "acme"); got != want {
			t.Errorf("%s: %v, want %v", text, got, want)
		}
	}
	if MentionsVendor("from dify import app", "dify") {
		t.Error("the repo's own name counted")
	}
}
