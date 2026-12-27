package scanner

import (
	"strings"
	"testing"
)

// Gaps found 12-27 by the "imported but only mentioned" check on scanned
// repos (langchain-ai/deepagents, zed-industries/zed). Fake keys only.

// A vendor class or module imported under a private alias (X as _X) is still
// that vendor's: the leading underscore is the app's naming, not the SDK's.
// Only a name the SDK itself marks private (_create_usage_metadata) is a helper.
func TestGap1227AliasedImport(t *testing.T) {
	// deepagents libs/code/deepagents_code/tools.py, trimmed: the import sits
	// inside a function, behind a TYPE_CHECKING import of the same class.
	deepagents := `from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from tavily import TavilyClient

_UNSET = object()
_tavily_client: TavilyClient | object | None = _UNSET


def _get_tavily_client() -> TavilyClient | None:
    global _tavily_client
    if _tavily_client is not _UNSET:
        return _tavily_client

    from deepagents_code.config import credentials

    if credentials.has_tavily:
        from tavily import TavilyClient as _TavilyClient

        _tavily_client = _TavilyClient(api_key=credentials.tavily_api_key)
    else:
        _tavily_client = None
    return _tavily_client


def _search_with_tavily(client: TavilyClient, *, query: str, max_results: int) -> object:
    return client.search(query, max_results=max_results)
`
	for name, c := range map[string]struct {
		file, body string
		want       map[string]string // provider -> tier ("" = no row)
	}{
		"py class under a private alias, inside a function": {"libs/code/deepagents_code/tools.py", deepagents,
			map[string]string{"tavily": TierCalled}},
		"py class under a private alias, module level": {"app/llm.py", "import os\n\nfrom groq import Groq as _Groq\n\nclient = _Groq(api_key=os.environ[\"GROQ_API_KEY\"])\n",
			map[string]string{"groq": TierCalled}},
		"py module under a private alias": {"app/embed.py", "import os\n\n\ndef embed(texts):\n    import cohere as _cohere\n\n    co = _cohere.ClientV2(api_key=os.environ[\"COHERE_API_KEY\"])\n    return co.embed(texts=texts, model=\"embed-v4.0\", input_type=\"search_document\")\n",
			map[string]string{"cohere": TierCalled}},
		"js class under a private alias": {"src/llm.ts", "import { Mistral as _Mistral } from \"@mistralai/mistralai\";\n\nexport const client = new _Mistral({ apiKey: process.env.MISTRAL_API_KEY });\n",
			map[string]string{"mistral": TierCalled}},
		// A default, namespace or require import is named by the app alone.
		"js default import under a private name": {"src/groq.js", "const _Groq = require(\"groq-sdk\");\n\nconst client = new _Groq({ apiKey: process.env.GROQ_API_KEY });\nmodule.exports = { client };\n",
			map[string]string{"groq": TierCalled}},
		"js namespace import under a private name": {"src/cohere.ts", "import * as _cohere from \"cohere-ai\";\n\nexport const co = new _cohere.CohereClientV2({ token: process.env.COHERE_API_KEY });\n",
			map[string]string{"cohere": TierCalled}},
		// The SDK's own private helper stays a helper under any alias.
		"py private helper under a public alias": {"app/usage.py", "from langchain_anthropic.chat_models import _create_usage_metadata as usage_metadata\n\n\ndef usage(u):\n    return usage_metadata(u)\n",
			map[string]string{"anthropic": TierMentioned}},
		// An alias that is only a type, never built: nothing is sent.
		"py aliased class used as a type only": {"app/types.py", "from typing import TYPE_CHECKING\n\nif TYPE_CHECKING:\n    from tavily import TavilyClient as _TavilyClient\n\n\ndef describe(client: \"_TavilyClient\") -> str:\n    return repr(client)\n",
			map[string]string{"tavily": TierMentioned}},
	} {
		inv, _ := scanTree(t, map[string]string{c.file: c.body})
		for id, want := range c.want {
			if got := tierOf(inv, id); got != want {
				t.Errorf("%s: %s tier = %q, want %q", name, id, got, want)
			}
		}
	}
	// The evidence is the constructor call under the alias (line 20).
	inv, _ := scanTree(t, map[string]string{"libs/code/deepagents_code/tools.py": deepagents})
	line := 0
	for _, f := range inv.Findings {
		if f.Kind == "vendor-call" && f.Provider == "tavily" {
			line = f.Line
		}
	}
	if line != 20 {
		t.Errorf("tavily vendor-call line = %d, want 20", line)
	}
}

// AWS SDK for Rust: every operation is a fluent builder on the client
// (client.converse()...send()), and the crate is often imported under an
// alias (use aws_sdk_bedrockruntime as bedrock). The scanner knew the method
// form and the constructor written with the full crate path, not the
// operation or the constructor reached through the client type under an alias
// (bedrock::Client::converse_stream(&client), bedrock::Client::new(&config)).
func TestGap1227RustBedrock(t *testing.T) {
	// zed crates/bedrock/src/bedrock.rs, trimmed.
	zed := `use anyhow::{Result, anyhow};
use aws_sdk_bedrockruntime as bedrock;
pub use aws_sdk_bedrockruntime as bedrock_client;
use aws_sdk_bedrockruntime::types::{GuardrailStreamConfiguration, InferenceConfiguration};
pub use bedrock::operation::converse_stream::ConverseStreamInput as BedrockStreamingRequest;

pub async fn stream_completion(
    client: bedrock::Client,
    request: Request,
) -> Result<BoxStream<'static, Result<BedrockStreamingResponse, anyhow::Error>>, BedrockError> {
    let mut response = bedrock::Client::converse_stream(&client)
        .model_id(request.model.clone())
        .set_messages(request.messages.into());

    let inference_config = InferenceConfiguration::builder()
        .set_max_tokens(request.max_tokens)
        .build();

    response = response.inference_config(inference_config);

    let output = response
        .customize()
        .mutate_request(move |http_request| {
            let headers = http_request.headers_mut();
        })
        .send()
        .await
        .map_err(|err| anyhow!(err))?;
    Ok(output)
}
`
	for name, c := range map[string]struct {
		file, body string
		want       map[string]string
	}{
		"operation through the aliased crate": {"crates/bedrock/src/bedrock.rs", zed, map[string]string{"bedrock": TierCalled}},
		"method form, converse": {"src/llm.rs", "use aws_sdk_bedrockruntime::Client;\nuse aws_sdk_bedrockruntime::types::Message;\n\npub async fn ask(client: &Client, msgs: Vec<Message>) -> anyhow::Result<String> {\n    let out = client\n        .converse()\n        .model_id(\"anthropic.claude-3-5-sonnet-20240620-v1:0\")\n        .set_messages(Some(msgs))\n        .send()\n        .await?;\n    Ok(format!(\"{:?}\", out.output()))\n}\n",
			map[string]string{"bedrock": TierCalled}},
		"method form, invoke_model with a response stream": {"src/stream.rs", "use aws_sdk_bedrockruntime::{primitives::Blob, Client};\n\npub async fn run(client: &Client, body: Vec<u8>) -> anyhow::Result<()> {\n    let _out = client.invoke_model_with_response_stream().model_id(\"amazon.titan-text-express-v1\").body(Blob::new(body)).send().await?;\n    Ok(())\n}\n",
			map[string]string{"bedrock": TierCalled}},
		"client built through the aliased crate": {"src/client.rs", "use aws_sdk_bedrockruntime as bedrock;\n\npub async fn client() -> bedrock::Client {\n    let config = aws_config::load_from_env().await;\n    bedrock::Client::new(&config)\n}\n",
			map[string]string{"bedrock": TierCalled}},
		// Types only: the file shapes a request and sends nothing.
		"types only": {"src/convert.rs", "use aws_sdk_bedrockruntime::types::{ContentBlock, ConversationRole, Message};\n\npub fn user(text: &str) -> Message {\n    Message::builder().role(ConversationRole::User).content(ContentBlock::Text(text.into())).build().unwrap()\n}\n",
			map[string]string{"bedrock": TierMentioned}},
		// The app's own converse() on another client, no Bedrock crate in the file.
		"converse on another client": {"src/chat.rs", "use crate::llm::LlmClient;\n\npub async fn ask(client: &LlmClient) -> anyhow::Result<String> {\n    let out = client.converse().send().await?;\n    Ok(out)\n}\n",
			map[string]string{"bedrock": ""}},
		// A unit-test module is not product code.
		"operation only in a test module": {"src/types.rs", "use aws_sdk_bedrockruntime::types::Message;\n\npub fn n(m: &[Message]) -> usize {\n    m.len()\n}\n\n#[cfg(test)]\nmod tests {\n    use super::*;\n\n    #[tokio::test]\n    async fn live() {\n        let client = aws_sdk_bedrockruntime::Client::new(&aws_config::load_from_env().await);\n        let _ = client.converse().model_id(\"amazon.nova-lite-v1:0\").send().await;\n    }\n}\n",
			map[string]string{"bedrock": TierMentioned}},
	} {
		inv, _ := scanTree(t, map[string]string{c.file: c.body})
		for id, want := range c.want {
			if got := tierOf(inv, id); got != want {
				t.Errorf("%s: %s tier = %q, want %q", name, id, got, want)
			}
		}
	}
	// The evidence is the operation (line 11), not an import.
	inv, _ := scanTree(t, map[string]string{"crates/bedrock/src/bedrock.rs": zed})
	var call Finding
	for _, f := range inv.Findings {
		if f.Kind == "call" && f.Provider == "bedrock" {
			call = f
		}
	}
	if call.Line != 11 || call.Match != "converse_stream" {
		t.Errorf("zed call = line %d match %q, want line 11, converse_stream", call.Line, call.Match)
	}
	if p := providerOf(inv, "bedrock"); p == nil || !p.Subprocessor {
		t.Fatalf("bedrock = %+v, want a subprocessor", p)
	}
}

// An OpenAI / Anthropic client class imported under an alias is the same
// carrier: its base URL decides where the data goes, exactly as under its own
// name (hermes-agent builds its Vertex client as "OpenAI as _VertexOpenAI"
// with a base URL from config, which is not OpenAI).
func TestGap1227AliasedCarrier(t *testing.T) {
	for name, c := range map[string]struct {
		file, body string // NAME is the class as written at the call site, IMP the import spec
		want       map[string]string
	}{
		"py no base url": {"app/llm.py", "from openai import IMP\n\n\ndef build(token):\n    return NAME(api_key=token)\n",
			map[string]string{"openai": TierCalled}},
		"py base url from config": {"app/llm.py", "from openai import IMP\n\n\ndef build(token, base_url):\n    client = NAME(api_key=token, base_url=base_url)\n    return client\n",
			map[string]string{"openai": "", configEndpoint: TierUnlisted}},
		"py local server": {"app/llm.py", "from openai import IMP\n\nclient = NAME(api_key=\"none\", base_url=\"http://localhost:8000/v1\")\n",
			map[string]string{"openai": "", "local": TierCalled}},
		"py another vendor's host": {"app/llm.py", "import os\n\nfrom openai import IMP\n\nclient = NAME(api_key=os.environ[\"DEEPSEEK_API_KEY\"], base_url=\"https://api.deepseek.com\")\n",
			map[string]string{"openai": "", "deepseek": TierCalled}},
		"js base url from config": {"src/llm.ts", "import { IMP } from \"openai\";\n\nexport const build = (key: string, cfg: { url: string }) => new NAME({ apiKey: key, baseURL: cfg.url });\n",
			map[string]string{"openai": "", configEndpoint: TierUnlisted}},
	} {
		for _, alias := range []string{"OpenAI", "OpenAI as LLMClient", "OpenAI as _VertexOpenAI"} {
			call := alias[strings.LastIndexByte(alias, ' ')+1:]
			inv, _ := scanTree(t, map[string]string{c.file: strings.NewReplacer("IMP", alias, "NAME", call).Replace(c.body)})
			for id, want := range c.want {
				if got := tierOf(inv, id); got != want {
					t.Errorf("%s, import %q: %s tier = %q, want %q", name, alias, id, got, want)
				}
			}
		}
	}
	// The same for Anthropic's client.
	inv, _ := scanTree(t, map[string]string{"app/claude.py": "from anthropic import AsyncAnthropic as _Client\n\n\ndef build(key, url):\n    return _Client(api_key=key, base_url=url)\n"})
	wantTiers(t, inv, map[string]string{"anthropic": "", configEndpoint: TierUnlisted})
}
