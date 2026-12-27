package scanner

import (
	"strings"
	"testing"
)

// Misses found 12-27 by lab/misshunt.py and its two wider passes on 104
// pinned open-source apps (lab/MISSHUNT-104.md). One test per cause, each with
// the shapes that must stay a mention. Fake keys only.

func tiersCase(t *testing.T, name string, files map[string]string, want map[string]string) {
	t.Helper()
	inv, _ := scanTree(t, files)
	for id, w := range want {
		if got := tierOf(inv, id); got != w {
			t.Errorf("%s: %s tier = %q, want %q", name, id, got, w)
		}
	}
}

// A factory called on the module of an inline dynamic import:
// (await import("@ai-sdk/xai")).createXai(settings). voideditor/void
// apps/desktop/src/main/providers/connections.ts builds eleven vendors' clients
// this way; only the ones with a constructor rule of their own were found.
func TestMisshunt104InlineDynamicImport(t *testing.T) {
	void := `import { defaultSettingsMiddleware } from "ai";

const COHERE_HEADERS = { "X-Client-Name": APP_NAME };

const PACKAGES: Partial<Record<string, (settings: Settings, id: string) => Promise<(modelId: string) => ProviderModel>>> = {
  "@ai-sdk/google": async (s) => (await import("@ai-sdk/google")).createGoogleGenerativeAI(s),
  "@ai-sdk/xai": async (s) => (await import("@ai-sdk/xai")).createXai(s),
  "@ai-sdk/mistral": async (s) => (await import("@ai-sdk/mistral")).createMistral(s),
  "@ai-sdk/cohere": async (s) => (await import("@ai-sdk/cohere")).createCohere({ ...s, headers: COHERE_HEADERS }),
  "@openrouter/ai-sdk-provider": async (s) => {
    const provider = (await import("@openrouter/ai-sdk-provider")).createOpenRouter({ ...s, headers: OPENROUTER_HEADERS });
    return (modelId) => provider.chat(modelId);
  },
};
`
	tiersCase(t, "void provider table", map[string]string{"apps/desktop/src/main/providers/connections.ts": void},
		map[string]string{"google-gemini": TierCalled, "xai": TierCalled, "mistral": TierCalled, "cohere": TierCalled, "openrouter": TierCalled})
	// A value read off the module, a type, or the bare module is no call.
	tiersCase(t, "no call on the module", map[string]string{"src/meta.ts": "export const loadVersion = async () => (await import(\"@ai-sdk/xai\")).VERSION;\n" +
		"export type Mod = typeof import(\"@ai-sdk/mistral\");\nexport const mod = async () => await import(\"@ai-sdk/cohere\");\n"},
		map[string]string{"xai": TierMentioned, "mistral": TierMentioned, "cohere": TierMentioned})
	// A base URL from config decides, as for a statically imported factory.
	tiersCase(t, "base url from config", map[string]string{"src/custom.ts": "export const build = async (cfg: { url: string }) =>\n  (await import(\"@ai-sdk/mistral\")).createMistral({ baseURL: cfg.url });\n"},
		map[string]string{"mistral": TierMentioned, configEndpoint: TierUnlisted})
	// A call quoted in a string is text.
	tiersCase(t, "in a string", map[string]string{"src/help.ts": "export const usage = \"const p = (await import('@ai-sdk/xai')).createXai(settings)\";\n"},
		map[string]string{"xai": TierMentioned})
}

// A dynamic import that is not behind "await": Effect's
// "const mod = yield* Effect.promise(() => import("@ai-sdk/cohere"))"
// (Kilo-Org/kilocode packages/core/src/plugin/provider/cohere.ts).
func TestMisshunt104YieldDynamicImport(t *testing.T) {
	kilo := `import { Effect } from "effect"
import { define } from "../internal"

export const CoherePlugin = define({
  id: "cohere",
  effect: Effect.fn(function* (ctx) {
    yield* ctx.aisdk.sdk(
      Effect.fn(function* (evt) {
        if (evt.package !== "@ai-sdk/cohere") return
        const mod = yield* Effect.promise(() => import("@ai-sdk/cohere"))
        evt.sdk = mod.createCohere(evt.options)
      }),
    )
  }),
})
`
	tiersCase(t, "kilocode cohere plugin", map[string]string{"packages/core/src/plugin/provider/cohere.ts": kilo}, map[string]string{"cohere": TierCalled})
	tiersCase(t, "plain yield", map[string]string{"src/saga.ts": "export function* load() {\n  const groq = yield import(\"groq-sdk\")\n  return new groq.Groq({ apiKey: process.env.GROQ_API_KEY })\n}\n"},
		map[string]string{"groq": TierCalled})
	// Loaded and never used: a mention.
	tiersCase(t, "loaded, not called", map[string]string{"src/warm.ts": "export const warm = Effect.fn(function* () {\n  const mod = yield* Effect.promise(() => import(\"@ai-sdk/cohere\"))\n  return Object.keys(mod)\n})\n"},
		map[string]string{"cohere": TierMentioned})
}

// A lazily loaded module kept on the object: this.fal = await
// import('@fal-ai/client'), then this.fal.createFalClient(...)
// (promptfoo src/providers/fal.ts).
func TestMisshunt104DynamicImportOnMember(t *testing.T) {
	fal := `export class FalImageGenerationProvider {
  private fal: typeof import('@fal-ai/client') | null = null;

  async runInference(prompt: string) {
    if (!this.fal) {
      try {
        this.fal = await import('@fal-ai/client');
      } catch (err) {
        throw new Error('The @fal-ai/client package is required.');
      }
    }
    const client = this.fal.createFalClient({
      credentials: this.apiKey,
    });
    const result = await client.subscribe(this.modelName, { input: { prompt } });
    return result.data;
  }
}
`
	tiersCase(t, "promptfoo fal provider", map[string]string{"src/providers/fal.ts": fal}, map[string]string{"fal": TierCalled})
	// The type annotation alone, or a member that only holds the module.
	tiersCase(t, "type and holder only", map[string]string{"src/holder.ts": "export class Holder {\n  private fal: typeof import('@fal-ai/client') | null = null;\n  async load() {\n    this.fal = await import('@fal-ai/client');\n    return this.fal !== null;\n  }\n}\n"},
		map[string]string{"fal": TierMentioned})
}

// A class taken from an awaited package loader that is named for loading
// and given the package name: ({ GoogleGenAI } = await
// loadOptionalPackage("@google/genai", ...)), then new GoogleGenAI({ apiKey })
// (heygen-com/hyperframes packages/cli/src/capture/contentExtractor.ts).
func TestMisshunt104PackageLoader(t *testing.T) {
	hyper := `import type { GoogleGenAIOptions } from "@google/genai";
import { loadOptionalPackage, type OptionalPackageModules } from "../utils/optionalPackages.js";

export async function caption(image: string, geminiKey: string | undefined, vertex: boolean) {
  let GoogleGenAI: OptionalPackageModules["@google/genai"]["GoogleGenAI"];
  try {
    ({ GoogleGenAI } = await loadOptionalPackage("@google/genai", "vision captioning"));
  } catch {
    return null;
  }
  let ai: InstanceType<typeof GoogleGenAI>;
  if (vertex) {
    ai = new GoogleGenAI({
      vertexai: true,
      project: process.env.GOOGLE_CLOUD_PROJECT,
      location: "us-central1",
    });
  } else {
    ai = new GoogleGenAI({ apiKey: geminiKey });
  }
  return ai.models.generateContent({ model: "gemini-2.5-flash", contents: image });
}
`
	tiersCase(t, "hyperframes captioning", map[string]string{"packages/cli/src/capture/contentExtractor.ts": hyper},
		map[string]string{"google-gemini": TierCalled, "google-vertex": TierCalled})
	tiersCase(t, "const destructuring", map[string]string{"src/tts.ts": "export async function speak(text: string) {\n  const { ElevenLabsClient } = await requirePeer(\"@elevenlabs/elevenlabs-js\");\n  const client = new ElevenLabsClient({ apiKey: process.env.ELEVENLABS_API_KEY });\n  return client.textToSpeech.convert(\"voice\", { text });\n}\n"},
		map[string]string{"elevenlabs": TierCalled})
	// Not a loader, a lowercase value, or a name that is never built.
	tiersCase(t, "not a loader or not a class", map[string]string{
		"src/cfg.ts":   "export async function cfg() {\n  const { Mistral } = await fetchSettings(\"@mistralai/mistralai\");\n  return new Mistral({ apiKey: \"fake-key\" });\n}\n",
		"src/keys.ts":  "export async function keys() {\n  const { apiKey } = await loadSecrets(\"groq-sdk\");\n  return apiKey();\n}\n",
		"src/names.ts": "export async function names() {\n  const { CohereClientV2 } = await loadPeer(\"cohere-ai\");\n  return typeof CohereClientV2;\n}\n",
	}, map[string]string{"mistral": "", "groq": "", "cohere": ""})
}

// An SDK's request function handed to a wrapper that calls it:
// trace_sdk_call(provider, base_url, dashscope.Generation.call, model=...,
// messages=...) (harry0703/MoneyPrinterTurbo app/providers/llm/adapters/qwen.py).
func TestMisshunt104CallablePassed(t *testing.T) {
	qwen := `from app.utils.request_logging import trace_sdk_call


def generate(*, prompt, model_name, llm_provider, api_key, base_url, request_timeout) -> str:
    import dashscope
    from dashscope.api_entities.dashscope_response import GenerationResponse

    response = trace_sdk_call(
        llm_provider, base_url, dashscope.Generation.call,
        model=model_name,
        messages=[{"role": "user", "content": prompt}],
        api_key=api_key,
    )
    if isinstance(response, GenerationResponse):
        return response.output.text
    raise Exception("empty response")
`
	tiersCase(t, "moneyprinterturbo qwen adapter", map[string]string{"app/providers/llm/adapters/qwen.py": qwen}, map[string]string{"dashscope": TierCalled})
	tiersCase(t, "run in a thread", map[string]string{"app/embed.py": "import asyncio\n\nimport dashscope\n\n\nasync def embed(texts):\n    return await asyncio.to_thread(dashscope.TextEmbedding.call, model=\"text-embedding-v3\", input=texts)\n"},
		map[string]string{"dashscope": TierCalled})
	// A class, a module attribute or a name check is not a request function.
	tiersCase(t, "not a request function", map[string]string{"app/checks.py": "import dashscope\n\n\ndef ready(resp):\n    ok = isinstance(resp, dashscope.Generation)\n    has = hasattr(dashscope.Generation, \"call\")\n    print(dashscope.version, dashscope.api_key)\n    return ok and has\n",
		"app/text.py": "HELP = \"pass (dashscope.Generation.call, model=...) to the tracer\"\n"},
		map[string]string{"dashscope": TierMentioned})
}

// SDK packages of vendors the catalog already has, missing from the index.
func TestMisshunt104KnownVendorPackages(t *testing.T) {
	// Claude Agent SDK (npm @anthropic-ai/claude-agent-sdk, pip claude-agent-sdk):
	// query() runs Claude Code, which sends to Anthropic unless the
	// environment routes it to a cloud.
	tiersCase(t, "claude agent sdk, ts", map[string]string{"src/agent.ts": "import { query } from \"@anthropic-ai/claude-agent-sdk\";\n\nexport async function run(prompt: string) {\n  for await (const message of query({ prompt, options: { allowedTools: [\"Read\"] } })) {\n    console.log(message);\n  }\n}\n"},
		map[string]string{"anthropic": TierCalled})
	tiersCase(t, "claude agent sdk, py", map[string]string{"app/agent.py": "from claude_agent_sdk import ClaudeAgentOptions, query\n\n\nasync def run(prompt: str):\n    async for message in query(prompt=prompt, options=ClaudeAgentOptions(allowed_tools=[\"Read\"])):\n        print(message)\n"},
		map[string]string{"anthropic": TierCalled})
	tiersCase(t, "claude agent sdk, types only", map[string]string{"src/types.ts": "import type { SDKMessage } from \"@anthropic-ai/claude-agent-sdk\";\n\nexport type Msg = SDKMessage;\n"},
		map[string]string{"anthropic": TierMentioned})
	// Google's Custom Search client for Go (WeKnora, pentagi).
	tiersCase(t, "go customsearch", map[string]string{"internal/web_search/google.go": "package web_search\n\nimport (\n\t\"context\"\n\n\t\"google.golang.org/api/customsearch/v1\"\n\t\"google.golang.org/api/option\"\n)\n\nfunc search(ctx context.Context, key, cx, q string) (*customsearch.Search, error) {\n\tsrv, err := customsearch.NewService(ctx, option.WithAPIKey(key))\n\tif err != nil {\n\t\treturn nil, err\n\t}\n\treturn srv.Cse.List().Context(ctx).Cx(cx).Q(q).Do()\n}\n"},
		map[string]string{"google-pse": TierCalled})
	tiersCase(t, "edge tts for node", map[string]string{"src/common/tts/edge-tts.ts": "import { EdgeTTS, listVoices } from 'edge-tts-universal'\n\nexport async function speak(text: string, voice: string) {\n    const tts = new EdgeTTS(text, voice)\n    return tts.synthesize()\n}\n"},
		map[string]string{"edge-tts": TierCalled})
	tiersCase(t, "venice ai sdk provider", map[string]string{"src/venice.ts": "import { createVenice } from \"venice-ai-sdk-provider\";\n\nexport const venice = createVenice({ apiKey: process.env.VENICE_API_KEY });\n"},
		map[string]string{"venice": TierCalled})
	// The AI SDK's own provider packages, one per vendor the catalog has.
	for pkg, c := range map[string]struct{ factory, id string }{
		"@ai-sdk/alibaba": {"createAlibaba", "dashscope"}, "@ai-sdk/moonshotai": {"createMoonshotAI", "moonshot"}, "@ai-sdk/minimax": {"createMiniMax", "minimax"},
		"@ai-sdk/huggingface": {"createHuggingFace", "huggingface"}, "@ai-sdk/klingai": {"createKlingAI", "kling"}, "@ai-sdk/elevenlabs": {"createElevenLabs", "elevenlabs"},
		"@ai-sdk/cartesia": {"createCartesia", "cartesia"}, "@ai-sdk/assemblyai": {"createAssemblyAI", "assemblyai"}, "@ai-sdk/deepgram": {"createDeepgram", "deepgram"},
		"@ai-sdk/fish-audio": {"createFishAudio", "fishaudio"}, "@ai-sdk/zai": {"createZai", "zhipu"}, "@ai-sdk/heygen": {"createHeyGen", "heygen"},
		"@ai-sdk/parallel": {"createParallel", "parallel"}, "@ai-sdk/meta": {"createMeta", "meta-llama"}, "@ai-sdk/voyage": {"createVoyage", "voyage"},
		"@ai-sdk/black-forest-labs": {"createBlackForestLabs", "bfl"}, "@ai-sdk/replicate": {"createReplicate", "replicate"}, "@ai-sdk/fal": {"createFal", "fal"},
		"@ai-sdk/bytedance": {"createByteDance", "byteplus"},
	} {
		tiersCase(t, pkg, map[string]string{"src/provider.ts": "import { " + c.factory + " } from \"" + pkg + "\";\n\nexport const provider = " + c.factory + "({ apiKey: process.env.PROVIDER_API_KEY });\n"},
			map[string]string{c.id: TierCalled})
	}
}

// Spring AI's model builders carry the same class names as LangChain4j's
// (VertexAiGeminiChatModel.builder()), under org.springframework.ai. The Java
// rule asked for a LangChain4j import, so OtterMind/Chat2DB's AiModelFactory
// read as a mention of Vertex AI.
func TestMisshunt104SpringAIBuilder(t *testing.T) {
	chat2db := `package ai.chat2db.community.web.api.adapter.ai;

import com.google.cloud.vertexai.VertexAI;
import org.springframework.ai.chat.client.ChatClient;
import org.springframework.ai.chat.model.ChatModel;
import org.springframework.ai.vertexai.gemini.VertexAiGeminiChatModel;
import org.springframework.ai.vertexai.gemini.VertexAiGeminiChatOptions;

public class AiModelFactory {
    private AiChatClient createVertexClient(AiRuntimeModel runtimeModel) {
        VertexAI vertexAI = new VertexAI(runtimeModel.getProjectId(), runtimeModel.getLocation());
        VertexAiGeminiChatOptions.Builder optionsBuilder = VertexAiGeminiChatOptions.builder()
                .model(runtimeModel.getModel());
        ChatModel chatModel = VertexAiGeminiChatModel.builder()
                .vertexAI(vertexAI)
                .defaultOptions(optionsBuilder.build())
                .build();
        return new AiChatClient(ChatClient.create(chatModel), vertexAI::close);
    }
}
`
	path := "server/web/src/main/java/ai/chat2db/community/web/api/adapter/ai/AiModelFactory.java"
	tiersCase(t, "chat2db vertex", map[string]string{path: chat2db}, map[string]string{"google-vertex": TierCalled})
	// OpenAI and Anthropic under Spring AI take their base URL on another
	// builder (OpenAiApi.builder().baseUrl(...)), so the model builder alone
	// does not say where the data goes: left to the endpoint rules.
	tiersCase(t, "spring ai openai model builder", map[string]string{"src/main/java/app/Llm.java": "package app;\n\nimport org.springframework.ai.openai.OpenAiChatModel;\nimport org.springframework.ai.openai.api.OpenAiApi;\n\npublic class Llm {\n    ChatModel build(Cfg cfg) {\n        OpenAiApi api = OpenAiApi.builder().apiKey(cfg.getApiKey()).baseUrl(cfg.getBaseUrl()).build();\n        return OpenAiChatModel.builder().openAiApi(api).build();\n    }\n}\n"},
		map[string]string{"openai": ""})
	// The same class name with neither library imported is the app's own.
	tiersCase(t, "own class of that name", map[string]string{"src/main/java/app/Own.java": "package app;\n\nimport app.models.VertexAiGeminiChatModel;\n\npublic class Own {\n    Object build() {\n        return VertexAiGeminiChatModel.builder().build();\n    }\n}\n"},
		map[string]string{"google-vertex": ""})
}

// A constant an SDK exports (CHROMIUM_FULL_VERSION, HUMAN_PROMPT) is not a
// client: a string method called on it is no request (openclaw
// extensions/microsoft/speech-provider.ts read CHROMIUM_FULL_VERSION.split()
// as a call once node-edge-tts was in the index).
func TestMisshunt104SDKConstant(t *testing.T) {
	tiersCase(t, "js constant", map[string]string{"src/ua.ts": "import { CHROMIUM_FULL_VERSION, TRUSTED_CLIENT_TOKEN } from \"node-edge-tts/dist/drm.js\";\n\nexport const major = CHROMIUM_FULL_VERSION.split(\".\")[0] || \"0\";\nexport const token = TRUSTED_CLIENT_TOKEN.trim();\n"},
		map[string]string{"edge-tts": TierMentioned})
	tiersCase(t, "py constant", map[string]string{"app/prompt.py": "from anthropic import AI_PROMPT, HUMAN_PROMPT\n\n\ndef wrap(text):\n    return HUMAN_PROMPT.strip() + text + AI_PROMPT.strip()\n"},
		map[string]string{"anthropic": TierMentioned})
	// A class is still a client.
	tiersCase(t, "js class next to a constant", map[string]string{"src/tts.ts": "import { EdgeTTS } from \"node-edge-tts\";\n\nexport const tts = new EdgeTTS({ voice: \"en-US-AriaNeural\" });\n"},
		map[string]string{"edge-tts": TierCalled})
}

// A require or dynamic import that the formatter moved to the next line:
//
//	const { createMoonshotAI } =
//	    require('@ai-sdk/moonshotai') as typeof import('@ai-sdk/moonshotai');
//
// (n8n packages/@n8n/agents/src/runtime/model/model-factory.ts).
func TestMisshunt104WrappedRequire(t *testing.T) {
	n8n := "export const builders = {\n\tmoonshotai: {\n\t\tbuild: (creds, model, fetch) => {\n\t\t\tconst { createMoonshotAI } =\n\t\t\t\trequire('@ai-sdk/moonshotai') as typeof import('@ai-sdk/moonshotai');\n\t\t\treturn createMoonshotAI({ ...creds, fetch })(model);\n\t\t},\n\t},\n};\n"
	tiersCase(t, "n8n model factory", map[string]string{"packages/agents/src/runtime/model/model-factory.ts": n8n}, map[string]string{"moonshot": TierCalled})
	tiersCase(t, "wrapped await import", map[string]string{"src/tts.ts": "export async function speak(text: string) {\n  const { ElevenLabsClient } =\n    await import(\"@elevenlabs/elevenlabs-js\");\n  return new ElevenLabsClient({ apiKey: process.env.ELEVENLABS_API_KEY }).textToSpeech.convert(\"v\", { text });\n}\n"},
		map[string]string{"elevenlabs": TierCalled})
	// The next line is something else: nothing is bound.
	tiersCase(t, "assignment of another value", map[string]string{"src/x.ts": "import type { Mistral } from \"@mistralai/mistralai\";\n\nexport function pick(a: unknown) {\n  const Client =\n    a as typeof Mistral;\n  return Client;\n}\n"},
		map[string]string{"mistral": TierMentioned})
}

// The Claude Agent SDK's tool decorator, in-process MCP server, hook matcher,
// options object and session-file readers make no request (AutoGPT
// backend/copilot/sdk/security_hooks.py builds HookMatcher(...) lists,
// tool_adapter.py decorates with tool(...); t3code claudeHistoryWorker.ts reads
// session files): alone they are a mention. query() and ClaudeSDKClient are
// the calls.
func TestMisshunt104SDKHelperNames(t *testing.T) {
	tiersCase(t, "agent sdk helpers only, py", map[string]string{"app/hooks.py": "from claude_agent_sdk import ClaudeAgentOptions, HookMatcher, create_sdk_mcp_server\nfrom claude_agent_sdk import tool as sdk_tool\n\n\n@sdk_tool(\"echo\", \"Echo the text\", {\"text\": str})\nasync def echo(args):\n    return {\"content\": [{\"type\": \"text\", \"text\": args[\"text\"]}]}\n\n\ndef build():\n    server = create_sdk_mcp_server(name=\"tools\", tools=[echo])\n    hooks = {\"PreToolUse\": [HookMatcher(matcher=\"*\", hooks=[])]}\n    return ClaudeAgentOptions(mcp_servers={\"tools\": server}, hooks=hooks)\n"},
		map[string]string{"anthropic": TierMentioned})
	tiersCase(t, "agent sdk helpers only, ts", map[string]string{"src/tools.ts": "import { createSdkMcpServer, tool } from \"@anthropic-ai/claude-agent-sdk\";\nimport { z } from \"zod\";\n\nconst echo = tool(\"echo\", \"Echo the text\", { text: z.string() }, async (args) => ({ content: [{ type: \"text\", text: args.text }] }));\n\nexport const server = createSdkMcpServer({ name: \"tools\", tools: [echo] });\n"},
		map[string]string{"anthropic": TierMentioned})
	tiersCase(t, "agent sdk session files only, ts", map[string]string{"src/history.ts": "import { forkSession, getSessionMessages } from \"@anthropic-ai/claude-agent-sdk\";\n\nexport async function history(id: string) {\n  const forked = await forkSession(id, {});\n  return getSessionMessages(forked.sessionId, {});\n}\n"},
		map[string]string{"anthropic": TierMentioned})
	tiersCase(t, "agent sdk namespace, settings only", map[string]string{"src/settings.ts": "export async function settings(cwd: string) {\n  const sdk = await import(\"@anthropic-ai/claude-agent-sdk\");\n  return sdk.resolveSettings({ cwd, settingSources: [\"local\"] });\n}\n"},
		map[string]string{"anthropic": TierMentioned})
	tiersCase(t, "agent sdk namespace, query", map[string]string{"src/run.ts": "export async function run(prompt: string) {\n  const sdk = await import(\"@anthropic-ai/claude-agent-sdk\");\n  for await (const message of sdk.query({ prompt, options: {} })) console.log(message);\n}\n"},
		map[string]string{"anthropic": TierCalled})
	tiersCase(t, "agent sdk module, py", map[string]string{"app/run.py": "import claude_agent_sdk\n\n\nasync def run(prompt: str):\n    async for message in claude_agent_sdk.query(prompt=prompt):\n        print(message)\n"},
		map[string]string{"anthropic": TierCalled})
	tiersCase(t, "agent sdk client, py", map[string]string{"app/run.py": "from claude_agent_sdk import ClaudeAgentOptions, ClaudeSDKClient\n\n\nasync def run(prompt: str):\n    async with ClaudeSDKClient(options=ClaudeAgentOptions()) as client:\n        await client.query(prompt)\n"},
		map[string]string{"anthropic": TierCalled})
}

// Vertex AI's multi-region endpoints live on aiplatform.<us|eu>.rep.googleapis.com
// (Regional Endpoint Platform), not on <region>-aiplatform.googleapis.com.
// kilocode packages/core/src/plugin/provider/google-vertex.ts builds that base
// URL for createVertexAnthropic; it was reported as an unlisted endpoint.
func TestMisshunt104VertexMultiRegionHost(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"src/vertex.ts": "import { createVertexAnthropic } from \"@ai-sdk/google-vertex/anthropic\";\n\nexport function build(project: string, location: string) {\n  return createVertexAnthropic({\n    project,\n    location,\n    baseURL: `https://aiplatform.${location}.rep.googleapis.com/v1/projects/${project}/locations/${location}/publishers/anthropic/models`,\n  });\n}\n",
		"src/eu.ts": "export async function predict(token: string, body: unknown) {\n  return fetch(\"https://aiplatform.eu.rep.googleapis.com/v1/projects/p/locations/eu/publishers/google/models/gemini-2.5-flash:generateContent\", {\n    method: \"POST\",\n    headers: { Authorization: `Bearer ${token}` },\n    body: JSON.stringify(body),\n  });\n}\n"})
	wantTiers(t, inv, map[string]string{"google-vertex": TierCalled})
	for _, p := range inv.Providers {
		if strings.HasPrefix(p.ID, "endpoint:") {
			t.Errorf("unlisted endpoint row %q for a Vertex host", p.ID)
		}
	}
}

// The SDK's HTTP client helper (DefaultAsyncHttpxClient, DefaultHttpxClient,
// DefaultAioHttpClient) makes no vendor request. skyvern/assist/agent.py builds
// AsyncAnthropic(base_url=base_url, http_client=DefaultAsyncHttpxClient(...)):
// the base URL decides, and the helper must not credit Anthropic.
func TestMisshunt104SDKHTTPClientHelper(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"app/agent.py": "from anthropic import (\n    AsyncAnthropic,\n    DefaultAsyncHttpxClient,\n)\nimport httpx\n\n\ndef client(api_key: str, base_url: str) -> AsyncAnthropic:\n    limits = httpx.Limits(max_connections=20)\n    return AsyncAnthropic(api_key=api_key, base_url=base_url, http_client=DefaultAsyncHttpxClient(limits=limits))\n",
		"app/oai.py": "from openai import DefaultHttpxClient, OpenAI\n\n\ndef client(base_url: str) -> OpenAI:\n    return OpenAI(api_key=\"not-needed\", base_url=base_url, http_client=DefaultHttpxClient(timeout=30))\n"})
	wantTiers(t, inv, map[string]string{"anthropic": "", "openai": ""})
	if providerOf(inv, configEndpoint) == nil {
		t.Errorf("no configured-endpoint row for a client whose base URL comes from a parameter")
	}
}

// A tracing wrapper of the OpenAI client imported under another name
// (import { OpenAI as PostHogOpenAI } from "@posthog/ai"; thunderbolt
// backend/src/inference/client.ts) is still that tracer's call, as it is under
// its own name. The alias went down the carrier path only and PostHog lost it.
func TestMisshunt104AliasedTracingWrapper(t *testing.T) {
	tiersCase(t, "aliased posthog wrapper", map[string]string{"src/client.ts": "import { OpenAI as PostHogOpenAI } from \"@posthog/ai\";\nimport { PostHog } from \"posthog-node\";\n\nconst posthog = new PostHog(process.env.POSTHOG_KEY ?? \"\");\n\nexport function client(apiKey: string) {\n  return new PostHogOpenAI({ apiKey, posthog });\n}\n"},
		map[string]string{"posthog-ai": TierCalled})
	tiersCase(t, "posthog wrapper, own name", map[string]string{"src/client.ts": "import { OpenAI } from \"@posthog/ai\";\nimport { PostHog } from \"posthog-node\";\n\nconst posthog = new PostHog(process.env.POSTHOG_KEY ?? \"\");\n\nexport function client(apiKey: string) {\n  return new OpenAI({ apiKey, posthog });\n}\n"},
		map[string]string{"posthog-ai": TierCalled})
}

// Two shapes that read an SDK name without sending: a sentinel returned or
// assigned ("return OMIT", pydantic-ai models/anthropic/__init__.py:927) and a
// method handed to introspection ("inspect.signature(anthropic.resources.
// messages.Messages.create)", opik message_adapter.py:217).
func TestMisshunt104SentinelAndIntrospection(t *testing.T) {
	tiersCase(t, "sentinel returned", map[string]string{"app/params.py": "from anthropic import OMIT\nfrom anthropic.types import ToolChoiceParam\n\n\ndef tool_choice(tools: list) -> ToolChoiceParam:\n    if not tools:\n        return OMIT\n    return {\"type\": \"auto\"}\n\n\nstop_sequences = OMIT\n"},
		map[string]string{"anthropic": TierMentioned})
	tiersCase(t, "method introspected", map[string]string{"app/adapter.py": "import inspect\n\nimport anthropic\n\n\ndef accepted_params() -> set:\n    signature = inspect.signature(anthropic.resources.messages.Messages.create)\n    return set(signature.parameters)\n"},
		map[string]string{"anthropic": TierMentioned})
	tiersCase(t, "method passed to a runner", map[string]string{"app/qwen.py": "import asyncio\n\nimport dashscope\n\n\nasync def embed(texts: list, key: str):\n    return await asyncio.to_thread(dashscope.TextEmbedding.call, model=\"text-embedding-v3\", input=texts, api_key=key)\n"},
		map[string]string{"dashscope": TierCalled})
}
