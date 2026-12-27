package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

// One vendor's SDK, another vendor's address: the row must name who gets the
// data (v0.5.19, the class of bug a user hit with OpenAI models on Bedrock).
func TestRoutedClients(t *testing.T) {
	const (
		groq  = "https://api.groq.com/openai/v1"
		agent = "from claude_agent_sdk import query\nasync def f(t):\n    async for m in query(prompt=t):\n        print(m)\n"
		genai = "from google import genai\nclient = genai.Client()\nclient.models.generate_content(model=\"gemini-2.5-flash\", contents=t)\n"
		env   = "import os\nfrom openai import OpenAI\nclient = OpenAI()\nclient.chat.completions.create(model=os.environ[\"M\"], messages=[])\n"
	)
	cases := map[string]struct {
		files map[string]string
		want  string // the one vendor called in code
		not   string // must not be called in code
	}{
		"arguments in a dict":    {map[string]string{"a.py": "from openai import OpenAI\ncfg = {\"base_url\": \"" + groq + "\"}\nclient = OpenAI(**cfg)\nclient.chat.completions.create(model=\"x\", messages=[])\n"}, "groq", "openai"},
		"legacy api_base":        {map[string]string{"a.py": "import openai\nopenai.api_base = \"" + groq + "\"\nopenai.ChatCompletion.create(model=\"x\", messages=[])\n"}, "groq", "openai"},
		"legacy azure":           {map[string]string{"a.py": "import openai\nopenai.api_type = \"azure\"\nopenai.api_base = E\nopenai.ChatCompletion.create(engine=\"x\", messages=[])\n"}, "azure-openai", "openai"},
		"legacy plain":           {map[string]string{"a.py": "import openai\nopenai.ChatCompletion.create(model=\"gpt-4o\", messages=[])\n"}, "openai", "azure-openai"},
		"azure under an alias":   {map[string]string{"a.py": "from openai import AzureOpenAI as OpenAI\nclient = OpenAI(azure_endpoint=E)\nclient.chat.completions.create(model=\"x\", messages=[])\n"}, "azure-openai", "openai"},
		"with_options":           {map[string]string{"a.py": "from openai import OpenAI\nclient = OpenAI().with_options(base_url=\"" + groq + "\")\nclient.chat.completions.create(model=\"x\", messages=[])\n"}, "groq", "openai"},
		"agent sdk env":          {map[string]string{"a.py": agent, ".env.example": "CLAUDE_CODE_USE_BEDROCK=1\n"}, "bedrock", "anthropic"},
		"agent sdk k8s":          {map[string]string{"a.py": agent, "k8s/d.yaml": "env:\n  - name: CLAUDE_CODE_USE_VERTEX\n    value: \"1\"\n"}, "google-vertex", "anthropic"},
		"agent sdk off":          {map[string]string{"a.py": agent, ".env.example": "# CLAUDE_CODE_USE_BEDROCK=1\nCLAUDE_CODE_USE_VERTEX=0\n"}, "anthropic", "bedrock"},
		"agent sdk behind an if": {map[string]string{"a.py": agent + "if cfg.bedrock:\n    os.environ[\"CLAUDE_CODE_USE_BEDROCK\"] = \"1\"\n"}, "anthropic", "bedrock"},
		"agent sdk compared":     {map[string]string{"a.ts": "import { query } from \"@anthropic-ai/claude-agent-sdk\";\nconst b = process.env.CLAUDE_CODE_USE_BEDROCK === \"1\";\nfor await (const m of query({ prompt: t })) console.log(m);\n"}, "anthropic", "bedrock"},
		"gemini env on":          {map[string]string{"a.py": genai, ".env.example": "GOOGLE_GENAI_USE_VERTEXAI=true\n"}, "google-vertex", "google-gemini"},
		"gemini env off":         {map[string]string{"a.py": genai, ".env.example": "GOOGLE_GENAI_USE_VERTEXAI=false\n"}, "google-gemini", "google-vertex"},
		"go genai vertex":        {map[string]string{"main.go": "package main\nimport \"google.golang.org/genai\"\nfunc main(){\n c, _ := genai.NewClient(ctx, &genai.ClientConfig{Backend: genai.BackendVertexAI})\n c.Models.GenerateContent(ctx, \"gemini-2.5-flash\", genai.Text(t), nil)\n}\n"}, "google-vertex", "google-gemini"},
		"cohere on bedrock":      {map[string]string{"a.py": "import cohere\nco = cohere.BedrockClientV2(aws_region=\"us-east-1\")\nco.chat(model=\"cohere.command-r\", messages=[])\n"}, "bedrock", "cohere"},
		"mistral on azure":       {map[string]string{"a.py": "from mistralai_azure import MistralAzure\nc = MistralAzure(azure_endpoint=E)\nc.chat.complete(model=\"m\", messages=[])\n"}, "azure-openai", "mistral"},
		"langchain js azure":     {map[string]string{"a.ts": "import { ChatOpenAI } from \"@langchain/openai\";\nconst llm = new ChatOpenAI({ azureOpenAIApiKey: k, azureOpenAIApiDeploymentName: \"d\" });\nawait llm.invoke(t);\n"}, "azure-openai", "openai"},
		"litellm api_base":       {map[string]string{"a.py": "from litellm import completion\ncompletion(model=\"openai/qwen\", api_base=\"" + groq + "\", messages=[])\n"}, "groq", "openai"},
		"litellm provider":       {map[string]string{"a.py": "from litellm import completion\ncompletion(model=\"anthropic.claude-sonnet-4-5\", custom_llm_provider=\"bedrock\", messages=[])\n"}, "bedrock", "anthropic"},
		"ai sdk gateway string":  {map[string]string{"a.ts": "import { generateText } from \"ai\";\nawait generateText({ model: \"openai/gpt-5\", prompt: t });\n"}, "vercel-ai-gateway", "openai"},
		"go option":              {map[string]string{"main.go": "package main\nimport (\n \"github.com/openai/openai-go/v2\"\n \"github.com/openai/openai-go/v2/option\"\n)\nfunc main(){\n c := openai.NewClient(option.WithBaseURL(\"" + groq + "\"))\n c.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{})\n}\n"}, "groq", "openai"},
		"go-openai config":       {map[string]string{"main.go": "package main\nimport openai \"github.com/sashabaranov/go-openai\"\nfunc main(){\n cfg := openai.DefaultConfig(key)\n cfg.BaseURL = \"" + groq + "\"\n c := openai.NewClientWithConfig(cfg)\n c.CreateChatCompletion(ctx, openai.ChatCompletionRequest{})\n}\n"}, "groq", "openai"},
		"rust config":            {map[string]string{"src/main.rs": "use async_openai::{Client, config::OpenAIConfig};\nasync fn f(){\n let c = OpenAIConfig::new().with_api_base(\"" + groq + "\");\n let client = Client::with_config(c);\n client.chat().create(r).await;\n}\n"}, "groq", "openai"},
		"mastra openrouter":      {map[string]string{"a.ts": "import { Agent } from \"@mastra/core/agent\";\nexport const a = new Agent({ name: \"a\", instructions: \"x\", model: \"openrouter/openai/gpt-5\" });\n"}, "openrouter", "openai"},
		"ruby azure":             {map[string]string{"a.rb": "require \"openai\"\nclient = OpenAI::Client.new(access_token: k, uri_base: ENV[\"U\"], api_type: :azure)\nclient.chat(parameters: { messages: [] })\n"}, "azure-openai", "openai"},
		"helicone passes on":     {map[string]string{"a.py": "from openai import OpenAI\nclient = OpenAI(base_url=\"https://oai.helicone.ai/v1\")\nclient.chat.completions.create(model=\"gpt-4o\", messages=[])\n"}, "openai", "anthropic"},
		"k8s base url":           {map[string]string{"a.py": env, "k8s/d.yaml": "env:\n  - name: OPENAI_BASE_URL\n    value: \"" + groq + "\"\n"}, "groq", "openai"},
		"spring base url": {map[string]string{"pom.xml": "<project><dependencies><dependency><groupId>org.springframework.ai</groupId><artifactId>spring-ai-starter-model-openai</artifactId></dependency></dependencies></project>\n",
			"src/main/resources/application.properties": "spring.ai.openai.base-url=https://api.groq.com/openai\nspring.ai.openai.api-key=${K}\n"}, "groq", "openai"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for f, s := range c.files {
				p := filepath.Join(dir, f)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			inv, err := Scan(dir, nil)
			if err != nil {
				t.Fatal(err)
			}
			tier := map[string]string{}
			for _, p := range inv.Providers {
				tier[p.ID] = p.Tier
			}
			if tier[c.want] != TierCalled || tier[c.not] == TierCalled {
				t.Errorf("want %s called and %s not: %v", c.want, c.not, tier)
			}
		})
	}
}
