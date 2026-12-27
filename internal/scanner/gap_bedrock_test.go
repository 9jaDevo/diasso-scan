package scanner

import "testing"

// A user calls OpenAI models on Amazon Bedrock with the OpenAI SDK and the scan
// said "OpenAI" (12-27). The request goes to AWS, under AWS's DPA and retention.
// Shapes from the AWS Bedrock docs and the openai / anthropic SDK docs.
func TestGapOpenAIModelsOnBedrock(t *testing.T) {
	const mantle = "https://bedrock-mantle.us-east-1.api.aws/openai/v1"
	py := "from openai import OpenAI\n\n"
	plain := py + "client = OpenAI()\nclient.responses.create(model=\"gpt-5.5\", input=\"hi\")\n"
	bedrock := map[string]string{"bedrock": TierCalled, "openai": "", configEndpoint: ""}
	for name, c := range map[string]struct {
		files map[string]string
		want  map[string]string // provider -> tier; "" = not called and not an unlisted endpoint
	}{
		"default client, Bedrock model id": {map[string]string{
			"a.py": py + "client = OpenAI()\nclient.responses.create(model=\"openai.gpt-oss-120b\", input=\"hi\")\n"}, bedrock},
		"default client, cross-region profile id, js": {map[string]string{
			"a.ts": "import OpenAI from 'openai';\nconst c = new OpenAI();\nawait c.responses.create({ model: 'us.openai.gpt-5.6-sol', input: 'hi' });\n"}, bedrock},
		"model id in a settings file": {map[string]string{
			"client.py":   py + "client = OpenAI()\n\ndef ask(q, model):\n    return client.responses.create(model=model, input=q)\n",
			"settings.py": "MODEL = \"us.openai.gpt-5.6-sol\"\n"}, bedrock},
		"required base URL setting": {map[string]string{
			"a.py": "import os\n" + py + "client = OpenAI(base_url=os.environ[\"OPENAI_BASE_URL\"], api_key=os.environ[\"OPENAI_API_KEY\"])\nclient.responses.create(model=\"global.openai.gpt-5.6-sol\", input=\"hi\")\n"}, bedrock},
		"LangChain ChatOpenAI": {map[string]string{
			"a.py": "from langchain_openai import ChatOpenAI\nllm = ChatOpenAI(model=\"openai.gpt-oss-120b\")\nllm.invoke(\"hi\")\n"}, bedrock},
		"env template sets the base URL": {map[string]string{
			"a.ts":         "import OpenAI from 'openai';\nconst c = new OpenAI();\nawait c.responses.create({ model: process.env.MODEL!, input: 'hi' });\n",
			".env.example": "OPENAI_API_KEY=\nOPENAI_BASE_URL=" + mantle + "\n"}, bedrock},
		"compose file sets the base URL": {map[string]string{
			"a.py":               py + "client = OpenAI()\n\ndef ask(q, m):\n    return client.responses.create(model=m, input=q)\n",
			"docker-compose.yml": "services:\n  app:\n    environment:\n      OPENAI_BASE_URL: " + mantle + "\n"}, bedrock},
		"Agents SDK with a Bedrock model": {map[string]string{
			"a.py":         "from agents import Agent, Runner\na = Agent(name=\"x\", instructions=\"y\", model=\"openai.gpt-5.4\")\nRunner.run_sync(a, \"hi\")\n",
			".env.example": "OPENAI_BASE_URL=" + mantle + "\n"}, bedrock},
		"BedrockOpenAI, py": {map[string]string{
			"a.py": "from openai import AsyncBedrockOpenAI\nclient = AsyncBedrockOpenAI(aws_region=\"us-east-1\")\nawait client.responses.create(model=MODEL, input=\"hi\")\n"}, bedrock},
		"BedrockOpenAI, js": {map[string]string{
			"a.ts": "import { BedrockOpenAI } from 'openai';\nconst c = new BedrockOpenAI({ awsRegion: 'us-east-1' });\nawait c.responses.create({ model, input: 'hi' });\n"}, bedrock},
		"provider=bedrock(), py": {map[string]string{
			"a.py": py + "from openai.providers import bedrock\nclient = OpenAI(\n    provider=bedrock(\n        region=\"us-west-2\",\n    )\n)\nclient.responses.create(model=MODEL, input=\"hi\")\n"}, bedrock},
		"provider: bedrock(), js": {map[string]string{
			"a.ts": "import OpenAI from 'openai';\nimport { bedrock } from 'openai/providers/bedrock/aws';\nconst c = new OpenAI({\n  provider: bedrock({ region: 'us-west-2' }),\n});\nawait c.responses.create({ model, input: 'hi' });\n"}, bedrock},
		"base URL from a BEDROCK_ setting": {map[string]string{
			"a.py": "import os\n" + py + "client = OpenAI(base_url=os.environ[\"BEDROCK_BASE_URL\"], api_key=k)\nclient.responses.create(model=MODEL, input=\"hi\")\n"}, bedrock},
		"Bedrock API key": {map[string]string{
			"a.py": "import os\n" + py + "client = OpenAI(base_url=os.getenv(\"LLM_URL\"), api_key=os.environ[\"AWS_BEARER_TOKEN_BEDROCK\"])\nclient.responses.create(model=MODEL, input=\"hi\")\n"}, bedrock},
		"base URL in a constant above": {map[string]string{
			"a.py": py + "BASE = \"" + mantle + "\"\nclient = OpenAI(base_url=BASE, api_key=k)\nclient.responses.create(model=MODEL, input=\"hi\")\n"}, bedrock},
		"Go option package": {map[string]string{
			"go.mod":  "module x\n\nrequire github.com/openai/openai-go/v3 v3.1.0\n",
			"main.go": "package main\n\nimport (\n\t\"github.com/openai/openai-go/v3\"\n\t\"github.com/openai/openai-go/v3/bedrock\"\n)\n\nfunc main() {\n\tclient := openai.NewClient(bedrock.WithRegion(\"us-east-1\"))\n\tclient.Responses.New(ctx, responses.ResponseNewParams{Model: \"openai.gpt-5.4\"})\n}\n"}, bedrock},
		"Claude on Bedrock Mantle": {map[string]string{
			"a.py": "from anthropic import AnthropicBedrockMantle\nclient = AnthropicBedrockMantle(aws_region=\"us-east-1\")\nclient.messages.create(model=\"anthropic.claude-opus-4-7\", max_tokens=9, messages=[])\n"},
			map[string]string{"bedrock": TierCalled, "anthropic": ""}},
		"Strands": {map[string]string{
			"a.py": "from strands import Agent\nfrom strands.models import BedrockModel\nm = BedrockModel(model_id=MODEL)\nAgent(model=m)(\"hi\")\n"}, bedrock},
		"Agno": {map[string]string{
			"a.py": "from agno.agent import Agent\nfrom agno.models.aws import AwsBedrock\nAgent(model=AwsBedrock(id=MODEL)).run(\"hi\")\n"}, bedrock},
		"smolagents": {map[string]string{
			"a.py": "from smolagents import CodeAgent, AmazonBedrockModel\nCodeAgent(model=AmazonBedrockModel(model_id=MODEL), tools=[]).run(\"hi\")\n"}, bedrock},
		"Go, Claude on Bedrock": {map[string]string{
			"main.go": "package main\n\nimport (\n\t\"github.com/anthropics/anthropic-sdk-go\"\n\t\"github.com/anthropics/anthropic-sdk-go/bedrock\"\n)\n\nfunc main() {\n\tclient := anthropic.NewClient(\n\t\tbedrock.WithLoadDefaultConfig(ctx),\n\t)\n\tclient.Messages.New(ctx, anthropic.MessageNewParams{Messages: []anthropic.MessageParam{\n\t\tanthropic.NewUserMessage(anthropic.NewTextBlock(\"hi\")),\n\t}})\n}\n"},
			map[string]string{"bedrock": TierCalled, "anthropic": ""}},
		"Go, Claude on Bedrock Mantle": {map[string]string{
			"main.go": "package main\n\nimport (\n\t\"github.com/anthropics/anthropic-sdk-go/v2\"\n\t\"github.com/anthropics/anthropic-sdk-go/v2/bedrock\"\n)\n\nfunc main() {\n\tclient, _ := bedrock.NewMantleClient(ctx, bedrock.MantleClientConfig{AWSRegion: \"us-east-1\"})\n\tclient.Messages.New(ctx, anthropic.MessageNewParams{Model: \"anthropic.claude-opus-5-5\"})\n}\n"},
			map[string]string{"bedrock": TierCalled, "anthropic": ""}},
		"Go, Claude on Vertex": {map[string]string{
			"main.go": "package main\n\nimport (\n\t\"github.com/anthropics/anthropic-sdk-go/v2\"\n\t\"github.com/anthropics/anthropic-sdk-go/v2/vertex\"\n)\n\nfunc main() {\n\tclient := anthropic.NewClient(\n\t\tvertex.WithGoogleAuth(ctx, \"global\", \"p\"),\n\t)\n\tclient.Messages.New(ctx, anthropic.MessageNewParams{MaxTokens: 5})\n}\n"},
			map[string]string{"google-vertex": TierCalled, "anthropic": ""}},
		"Go, options in a slice": {map[string]string{
			"main.go": "package main\n\nimport (\n\t\"github.com/anthropics/anthropic-sdk-go/v2\"\n\t\"github.com/anthropics/anthropic-sdk-go/v2/option\"\n\t\"github.com/anthropics/anthropic-sdk-go/v2/vertex\"\n)\n\nfunc main() {\n\topts := []option.RequestOption{vertex.WithGoogleAuth(ctx, \"global\", \"p\")}\n\tclient := anthropic.NewClient(opts...)\n\tclient.Messages.New(ctx, anthropic.MessageNewParams{MaxTokens: 5})\n}\n"},
			map[string]string{"google-vertex": TierCalled, "anthropic": ""}},
		"Go, OpenAI SDK on Azure": {map[string]string{
			"main.go": "package main\n\nimport (\n\t\"github.com/openai/openai-go/v3\"\n\t\"github.com/openai/openai-go/v3/azure\"\n)\n\nfunc main() {\n\tclient := openai.NewClient(\n\t\tazure.WithEndpoint(endpoint, \"2024-06-01\"),\n\t)\n\tclient.Responses.New(ctx, responses.ResponseNewParams{Input: in(openai.String(\"hi\"))})\n}\n"},
			map[string]string{"azure-openai": TierCalled, "openai": ""}},
		"Java, Claude on Bedrock": {map[string]string{
			"src/main/java/app/App.java": "package app;\nimport com.anthropic.bedrock.backends.BedrockMantleBackend;\nimport com.anthropic.client.okhttp.AnthropicOkHttpClient;\nclass App {\n  void run() {\n    var client = AnthropicOkHttpClient.builder()\n        .backend(BedrockMantleBackend.fromEnv())\n        .build();\n    client.messages().create(p);\n  }\n}\n"},
			map[string]string{"bedrock": TierCalled, "anthropic": ""}},
		"Ruby, Claude on Bedrock": {map[string]string{
			"app.rb": "require \"anthropic\"\nclient = Anthropic::BedrockMantleClient.new(aws_region: \"us-east-1\")\nclient.messages.create(model: m, max_tokens: 9, messages: [])\n"},
			map[string]string{"bedrock": TierCalled, "anthropic": ""}},
		"Ruby, Claude on Vertex": {map[string]string{
			"app.rb": "require \"anthropic\"\nclient = Anthropic::VertexClient.new(region: \"global\", project_id: \"p\")\nclient.messages.create(model: m, max_tokens: 9, messages: [])\n"},
			map[string]string{"google-vertex": TierCalled, "anthropic": ""}},
		"Ruby, OpenAI SDK on Azure": {map[string]string{
			"app.rb": "require \"openai\"\nclient = OpenAI::Client.new(\n  provider: OpenAI::Providers.azure(\n    endpoint: ENV.fetch(\"X\")\n  )\n)\nclient.responses.create(model: m, input: \"hi\")\n"},
			map[string]string{"azure-openai": TierCalled, "openai": ""}},
		"Pydantic AI, Claude on Bedrock": {map[string]string{
			"a.py": "from anthropic import AsyncAnthropicBedrockMantle\nfrom pydantic_ai import Agent\nfrom pydantic_ai.models.anthropic import AnthropicModel\nfrom pydantic_ai.providers.anthropic import AnthropicProvider\n\nc = AsyncAnthropicBedrockMantle()\nmodel = AnthropicModel('anthropic.claude-haiku-4-5', provider=AnthropicProvider(anthropic_client=c))\nAgent(model).run_sync('hi')\n"},
			map[string]string{"bedrock": TierCalled, "anthropic": ""}},
		"Pydantic AI, Vercel gateway": {map[string]string{
			"a.py": "from pydantic_ai import Agent\nfrom pydantic_ai.models.openai import OpenAIChatModel\nfrom pydantic_ai.providers.vercel import VercelProvider\n\nmodel = OpenAIChatModel('anthropic/claude-sonnet-4-5', provider=VercelProvider(api_key=k))\nAgent(model).run_sync('hi')\n"},
			map[string]string{"vercel-ai-gateway": TierCalled, "openai": ""}},
		"Pydantic AI, its own gateway in front of OpenAI": {map[string]string{
			"a.py": "from pydantic_ai import Agent\nfrom pydantic_ai.models.openai import OpenAIChatModel\nfrom pydantic_ai.providers.gateway import gateway_provider\n\nprovider = gateway_provider('openai', api_key=k)\nmodel = OpenAIChatModel('gpt-5.5', provider=provider)\nAgent(model).run_sync('hi')\n"},
			map[string]string{"openai": TierCalled}},
		// The other clouds that take a maker-prefixed id.
		"OCI": {map[string]string{
			"a.py": py + "c = OpenAI(base_url=\"https://inference.generativeai.us-chicago-1.oci.oraclecloud.com/20231130/actions/v1\", api_key=k)\nc.chat.completions.create(model=\"openai.gpt-oss-120b\", messages=[])\n"},
			map[string]string{"oci-genai": TierCalled, "openai": "", "bedrock": "none"}},
		"env template sets another vendor's base URL": {map[string]string{
			"a.py":         py + "client = OpenAI()\n\ndef ask(q, m):\n    return client.chat.completions.create(model=m, messages=q)\n",
			".env.example": "OPENAI_BASE_URL=https://openrouter.ai/api/v1\n"},
			map[string]string{"openrouter": TierCalled, "openai": ""}},

		// OpenAI itself stays OpenAI.
		"plain OpenAI": {map[string]string{"a.py": plain}, map[string]string{"openai": TierCalled, "bedrock": "none"}},
		"OpenAI next to boto3 Bedrock": {map[string]string{
			"a.py": plain + "import boto3\nb = boto3.client(\"bedrock-runtime\")\nb.converse(modelId=\"openai.gpt-oss-120b-1:0\", messages=[])\n"},
			map[string]string{"openai": TierCalled, "bedrock": TierCalled}},
		"OpenAI in one file, Bedrock id used by boto3 in another": {map[string]string{
			"a.py": py + "client = OpenAI()\n\ndef ask(q, m):\n    return client.responses.create(model=m, input=q)\n",
			"b.py": "import boto3\nb = boto3.client(\"bedrock-runtime\")\nb.converse(modelId=\"openai.gpt-oss-120b-1:0\", messages=[])\n"},
			map[string]string{"openai": TierCalled, "bedrock": TierCalled}},
		"commented base URL": {map[string]string{"a.py": plain, ".env.example": "# OPENAI_BASE_URL=" + mantle + "\n"},
			map[string]string{"openai": TierCalled}},
		"OpenAI model id against a Bedrock template": {map[string]string{"a.py": plain, ".env.example": "OPENAI_BASE_URL=" + mantle + "\n"},
			map[string]string{"openai": TierCalled}},
		"two base URLs in the templates": {map[string]string{
			"a.py":         py + "client = OpenAI()\n\ndef ask(q, m):\n    return client.responses.create(model=m, input=q)\n",
			".env.example": "OPENAI_BASE_URL=https://api.openai.com/v1\n", "deploy/.env.example": "OPENAI_BASE_URL=" + mantle + "\n"},
			map[string]string{"openai": TierCalled}},
		"the app's own BedrockModel class": {map[string]string{
			"a.py": plain + "\nclass BedrockModel(models.Model):\n    name = models.CharField()\n"},
			map[string]string{"openai": TierCalled, "bedrock": "none"}},
		"Go, plain Anthropic": {map[string]string{
			"main.go": "package main\n\nimport \"github.com/anthropics/anthropic-sdk-go\"\n\nfunc main() {\n\tclient := anthropic.NewClient()\n\tclient.Messages.New(ctx, anthropic.MessageNewParams{Messages: []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(\"hi\"))}})\n}\n"},
			map[string]string{"anthropic": TierCalled, "bedrock": "none"}},
		// Anthropic runs these two itself and is the processor (its docs, Microsoft's docs).
		"Claude Platform on AWS": {map[string]string{
			"a.py": "from anthropic import AnthropicAWS\nc = AnthropicAWS(aws_region=\"us-east-1\")\nc.messages.create(model=\"claude-opus-4-7\", max_tokens=9, messages=[])\n"},
			map[string]string{"anthropic": TierCalled, "bedrock": "none"}},
		"Claude in Microsoft Foundry": {map[string]string{
			"a.py": "from anthropic import AnthropicFoundry\nc = AnthropicFoundry(resource=\"r\")\nc.messages.create(model=\"claude-opus-4-7\", max_tokens=9, messages=[])\n"},
			map[string]string{"anthropic": TierCalled}},
	} {
		t.Run(name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			for id, want := range c.want {
				got := tierOf(inv, id)
				switch {
				case want == "none" && got != "",
					want == "" && got != "" && got != TierMentioned,
					want != "" && want != "none" && got != want:
					t.Errorf("%s: tier %q, want %q", id, got, want)
				}
			}
		})
	}
}
