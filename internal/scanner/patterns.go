package scanner

import (
	"regexp"
)

// declRe: text before a name that declares it rather than calls it (Java /
// C# constructors and records, Kotlin and Swift classes). Go-kind files only:
// a Python class that subclasses an SDK base is the app's own client and
// keeps its row (DB-GPT's JinaEmbeddings posts to api.jina.ai).
var declRe = regexp.MustCompile(`\b(?:record|class|struct|interface|enum|fun|func|public|private|protected|internal)\s+$`)

// fnDeclRe: "function" / "def" right before the name declares the app's own
// function (Dub's icon component `export function OpenAI(props)`), any language.
var fnDeclRe = regexp.MustCompile(`\b(?:function|def)\s+$`)

// methodDeclRe: modifiers and a return type before the name (public static
// IKernelBuilder AddOpenAIChatCompletion(): the app's own method, #59.
var methodDeclRe = regexp.MustCompile(`\b(?:public|private|protected|internal|static)\s[\w<>\[\]?, .]*\s$`)

// pi-ai (@earendil-works/pi-ai, formerly @mariozechner/pi-ai): a
// multi-provider LLM library whose getModel(provider, model) names the
// vendor. ponytail: the providers in our table; a literal provider only.
var (
	piPkgRe      = regexp.MustCompile(`^@(?:earendil-works|mariozechner)/pi-ai(?:/|$)`)
	piGetModelRe = regexp.MustCompile("\\bgetModel\\(\\s*[\"'`]([\\w-]+)[\"'`]")
	piProviders  = map[string]string{"anthropic": "anthropic", "openai": "openai", "openai-codex": "openai", "google": "google-gemini", "google-vertex": "google-vertex",
		"amazon-bedrock": "bedrock", "azure-openai-responses": "azure-openai", "mistral": "mistral", "groq": "groq", "cerebras": "cerebras", "xai": "xai",
		"openrouter": "openrouter", "deepseek": "deepseek", "zai": "zhipu", "vercel-ai-gateway": "vercel-ai-gateway", "huggingface": "huggingface", "fireworks": "fireworks"}
)

// bifrostProviders: Bifrost's schemas.ModelProvider constants (a Go LLM
// gateway library; the provider is the admin's pick, so each one the code
// names is a provider it can send prompts to). ponytail: the import's default
// name "schemas" only, and the providers in our table.
var (
	bifrostProviders = map[string]string{"OpenAI": "openai", "Azure": "azure-openai", "Anthropic": "anthropic", "Bedrock": "bedrock",
		"Cohere": "cohere", "Vertex": "google-vertex", "Gemini": "google-gemini", "Mistral": "mistral", "Groq": "groq",
		"OpenRouter": "openrouter", "Perplexity": "perplexity", "Cerebras": "cerebras", "XAI": "xai", "Ollama": "ollama"}
	bifrostProviderRe = regexp.MustCompile(`\bschemas\.(OpenAI|Azure|Anthropic|Bedrock|Cohere|Vertex|Gemini|Mistral|Groq|OpenRouter|Perplexity|Cerebras|XAI|Ollama)\b`)
)

// skEndpointRe: an endpoint argument, named or a positional new Uri(...).
var skEndpointRe = regexp.MustCompile(`\bendpoint\s*:\s*|,\s*new\s+Uri\(`)

// litePinRe: a LiteLLM pin in a pip constraints file. OpenHands' launcher
// installs its agent-server with config/python-constraints.txt, the only
// place the repo names LiteLLM, and its UI picks "openai/..." model ids.
var litePinRe = regexp.MustCompile(`(?i)^\s*litellm\s*(?:[=<>~!\[;]|$)`)

// liteDefRe: the text up to a LiteLLM-style match that defines a function or
// class of that name (def completion(, class LLM() rather than calling it.
var liteDefRe = regexp.MustCompile(`\b(?:def|function|class)\s+\w+\($`)

var exampleKeyRe = regexp.MustCompile(`(?i)(?:placeholder|example|examples|hint|sample)\w*["']?\s*(?:=|:)\s*\{?$`)
