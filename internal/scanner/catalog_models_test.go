package scanner

import (
	"strings"
	"testing"
)

// Current model ids the scanner once missed; found by comparing it with models.dev.
func TestCurrentModelIDs(t *testing.T) {
	for id, want := range map[string]string{
		"claude-fable-5-2": "anthropic", "claude-opus-5-5@default": "anthropic", "gpt-6-astra-healthcare": "openai",
		"deepseek-v4-pro": "deepseek", "deepseek-v4-1-flash": "deepseek", "sonar-pro": "perplexity", "glm-5.3-flash": "zhipu",
		"kimi-k3.1-pro": "moonshot", "MiniMax-M4": "minimax", "qwen-max": "dashscope", "grok-imagine-video-1.5": "xai", "gemma-4-31b-it": "open",
	} {
		if f, ok := classifyModel(id); !ok || f.family != want {
			t.Errorf("%s: family %q, want %q", id, f.family, want)
		}
	}
	for id, region := range map[string]string{
		"anthropic.claude-opus-4-7": "", "au.anthropic.claude-sonnet-5-5": "au", "jp.anthropic.claude-haiku-5-5": "jp", "amazon.nova-2-lite": "",
	} {
		if f, ok := classifyModel(id); !ok || f.Provider != "bedrock" || (region != "") != (f.Region != "") {
			t.Errorf("%s: %+v, want bedrock", id, f)
		}
	}
	for _, s := range []string{"sonar-project", "glm-test", "kimi-chat", "anthropic.claude-client", "amazon.s3-bucket-1", "ca.example.site-1", "sonar"} {
		if f, ok := classifyModel(s); ok {
			t.Errorf("%q read as a model: %+v", s, f)
		}
	}
	for id := range catalogModels {
		if _, ok := classifyModel(id); !ok {
			t.Errorf("models.dev id %s not recognized", id)
		}
	}
}

// You.com serves kimi-k3: the client's address says who gets the prompt, not the model's name.
func TestModelNameDoesNotOverrideAddress(t *testing.T) {
	src := "from openai import OpenAI\nclient = OpenAI(base_url=\"https://api.you.com/v1\")\nclient.chat.completions.create(model=\"kimi-k3\", messages=[])\n"
	_, out := scanTree(t, map[string]string{"main.py": src})
	if strings.Contains(out, "Moonshot") {
		t.Errorf("Moonshot listed for a You.com call:\n%s", out)
	}
}

// Key names that belong to one vendor. General cloud keys (AWS_REGION, GOOGLE_API_KEY) stay out on purpose.
func TestVendorKeyNames(t *testing.T) {
	for key, want := range map[string]string{"KIMI_API_KEY": "moonshot", "ZHIPU_API_KEY": "zhipu", "WATSONX_AI_APIKEY": "ibm-watsonx", "GOOGLE_VERTEX_PROJECT": "google-vertex", "AWS_REGION": "", "HF_TOKEN": ""} {
		if envIndex[key] != want {
			t.Errorf("%s: %q, want %q", key, envIndex[key], want)
		}
	}
}
