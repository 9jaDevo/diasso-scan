package scanner

import "testing"

// Vendors three public repos call that v0.5.35 listed as only mentioned
// (sigoden/aichat, Taewan-P/gpt_mobile, assafelovic/gpt-researcher).

// Rust: a host built with format!, handed to a request helper in a struct.
func TestHostInRequestStruct(t *testing.T) {
	rs := func(call string) map[string]string {
		return one("src/bedrock.rs", "fn ask(client: &Client, region: String, body: String) -> Result<R> {\n    let host = format!(\"bedrock-runtime.{region}.amazonaws.com\");\n    let uri = format!(\"/model/{}/converse\", m);\n"+call+"\n}\n")
	}
	const args = "        &AwsCredentials {\n            region,\n        },\n        AwsRequest {\n            method: Method::POST,\n            "
	checkCalled(t, []calledCase{
		{"shorthand", rs("    aws_fetch(\n        client,\n" + args + "host,\n            uri,\n        },\n    )"), "bedrock"},
		{"key", rs("    aws_fetch(client, AwsRequest { method: Method::POST, host: host.clone(), uri })"), "bedrock"},
		{"go", one("a.go", "package a\n\nfunc ask(region string) error {\n\thost := \"bedrock-runtime.\" + region\n\t_ = host\n\tapi := \"api.openai.com\"\n\treturn doRequest(ctx, &Req{Method: \"POST\", Host: api})\n}\n"), "openai"},

		{"not a request", rs("    log_target(\n        client,\n" + args + "host,\n            uri,\n        },\n    )"), ""},
		{"not an argument", rs("    let r = AwsRequest {\n        host,\n        uri,\n    };"), ""},
		{"another field", rs("    aws_fetch(client, AwsRequest { label: host, uri })"), ""},
		{"another struct's field", rs("    let c = Info { host };\n    aws_fetch(client, AwsRequest { uri })"), ""},
		{"only printed", rs("    println!(\"{}\", host);"), ""},
	})
}

// Rust and Kotlin: an address picked by an if block.
func TestAddressFromIfBlock(t *testing.T) {
	const a, b = "https://aiplatform.googleapis.com/v1/projects/{p}", "https://{location}-aiplatform.googleapis.com/v1/projects/{p}"
	rs := func(name, tail string) map[string]string {
		return one("src/vertex.rs", "fn prepare(location: &str, p: &str) -> String {\n    let "+name+" = if location == \"global\" {\n        format!(\""+a+"\")\n    } else {\n        format!(\""+b+"\")\n    };\n"+tail+"\n}\n")
	}
	kt := func(name string) map[string]string {
		return one("a.kt", "fun ask(eu: Boolean): String {\n    val "+name+" = if (eu) {\n        \"https://api.openai.com/v1\"\n    } else {\n        \"https://api.groq.com/openai/v1\"\n    }\n    return "+name+"\n}\n")
	}
	checkCalled(t, []calledCase{
		{"base url", rs("base_url", "    format!(\"{base_url}/google/models/m:predict\")"), "google-vertex"},
		{"sent by name", rs("target", "    client.post(target).send()"), "google-vertex"},
		{"kotlin", kt("baseUrl"), "groq,openai"},

		{"a label", rs("label", "    label.to_string()"), ""},
		{"kotlin label", kt("label"), ""},
		{"a plain if", one("src/a.rs", "fn f(g: bool) {\n    let base_url = x;\n    if g {\n        show(\n            \""+a+"\"\n        )\n    }\n}\n"), ""},
	})
}

// Kotlin: an address in the slot of a constructor property named for one.
func TestKotlinAddressProperty(t *testing.T) {
	kt := func(prop string) map[string]string {
		return one("a.kt", "val PROVIDERS = mapOf(\n    Type.EXA to SearchProvider(Provider.EXA, \"https://api.exa.ai/search\")\n)\n\nprivate data class SearchProvider(\n    val provider: Provider,\n    "+prop+"\n)\n")
	}
	checkCalled(t, []calledCase{
		{"endpoint", kt("val defaultEndpointUrl: String"), "exa"},
		{"after a function type", one("a.kt", "class Tool(private val f: (Int) -> Unit, private val baseUrl: String)\n\nval t = Tool(g, \"https://api.exa.ai/search\")\n"), "exa"},

		{"web page", kt("val website: String"), ""},
		{"another slot", kt("val label: String, val endpointUrl: String = \"\""), ""},
	})
}

// Python: a table of addresses read with .get().
func TestAddressTableGet(t *testing.T) {
	py := func(use string) map[string]string {
		return one("minimax.py", "import os\n\nENDPOINTS = {\n    \"global\": {\n        \"openai\": \"https://api.minimax.io/v1\",\n        \"docs\": \"https://api.minimax.io/docs\",\n    },\n}\n\ndef get_base_url(protocol):\n"+use+"\n")
	}
	checkCalled(t, []calledCase{
		{"get", py("    base_url = os.getenv(name) or ENDPOINTS.get(region, {}).get(protocol)\n    return base_url"), "minimax"},
		{"literal key", py("    return requests.post(ENDPOINTS.get(region, {}).get(\"openai\"), json=b)"), "minimax"},

		{"another entry", py("    return requests.post(ENDPOINTS.get(region, {}).get(\"other\"), json=b)"), ""},
		{"printed", py("    print(ENDPOINTS.get(region, {}).get(protocol))"), ""},
	})
}

func TestLeonardoAndVultr(t *testing.T) {
	const leo = "leonardo-ai-sdk\n"
	checkCalled(t, []calledCase{
		{"leonardo python", map[string]string{"requirements.txt": leo, "a.py": "from leonardo_ai_sdk import LeonardoAiSDK\n\nsdk = LeonardoAiSDK(bearer_auth=key)\nres = sdk.image.create_generation(request={\"prompt\": p})\n"}, "leonardo"},
		{"leonardo js", one("a.ts", "import { Leonardo } from \"@leonardo-ai/sdk\";\nconst leonardo = new Leonardo({ bearerAuth: key });\nconst r = await leonardo.image.createGeneration({ prompt });\n"), "leonardo"},
		{"leonardo request", one("a.js", "const BASE = 'https://cloud.leonardo.ai/api/rest/v1';\nexport const go = (b) => fetch(`${BASE}/generations`, { method: 'POST', body: b });\n"), "leonardo"},
		{"vultr", one("a.py", "import os\nfrom openai import OpenAI\nclient = OpenAI(base_url=\"https://api.vultrinference.com/v1\", api_key=os.environ[\"VULTR_INFERENCE_API_KEY\"])\nclient.chat.completions.create(model=\"m\", messages=[])\n"), "vultr-inference"},

		{"leonardo dependency only", one("requirements.txt", leo), ""},
		{"leonardo web app", one("a.js", "const link = 'https://app.leonardo.ai/';\nexport default link;\n"), ""},
		{"vultr key only", one("a.py", "import os\nkey = os.environ[\"VULTR_INFERENCE_API_KEY\"]\n"), ""},
		{"vultr cloud", one("a.py", "import requests\nrequests.post(\"https://api.vultr.com/v2/instances\", json=b)\n"), ""},
	})
}

// Rust: a URL built with format! and stored first is sent like a plain one.
func TestFormatURLStored(t *testing.T) {
	rs := func(url, use string) map[string]string {
		return one("src/a.rs", "async fn ask(client: &Client, b: Value) {\n    let target = format!(\n        \""+url+"\",\n        b.id\n    );\n    let payload = json!({\"model\": \"m\", \"messages\": b});\n    "+use+"\n}\n")
	}
	const send = "client.post(&target).json(&payload).send().await;"
	checkCalled(t, []calledCase{
		{"sent", rs("https://api.openai.com/v1/responses/{}", send), "openai"},
		{"printed", rs("https://api.openai.com/v1/responses/{}", "println!(\"{}\", target);"), ""},
	})
	for url, want := range map[string]string{
		"https://api.newmodel.example-ai.dev/v1/{}/chat/completions": "endpoint:api.newmodel.example-ai.dev",
		"https://cloudresourcemanager.googleapis.com/v1/projects/{}": "",
	} {
		inv, _ := scanTree(t, rs(url, send))
		got := ""
		for _, p := range inv.Providers {
			if p.Tier == TierUnlisted {
				got = p.ID
			}
		}
		if got != want {
			t.Errorf("%s: unlisted %q, want %q", url, got, want)
		}
	}
}

// Google and AWS AI services and Roboflow: SDK, plain request, and what is not a call.
func TestCloudAIServices(t *testing.T) {
	js := func(url string) map[string]string {
		return one("a.ts", "export const go = (region: string, body: string) => fetch("+url+", { method: \"POST\", body });\n")
	}
	checkCalled(t, []calledCase{
		{"translate v2", one("a.py", "from google.cloud import translate_v2 as translate\n\nclient = translate.Client()\nclient.translate(text, target_language=\"de\")\n"), "google-translate"},
		{"translate v3", one("a.py", "from google.cloud import translate_v3\n\nclient = translate_v3.TranslationServiceClient()\nclient.translate_text(contents=[text])\n"), "google-translate"},
		{"translate js", one("a.ts", "import { v2 } from \"@google-cloud/translate\";\nconst t = new v2.Translate();\nawait t.translate(text, \"de\");\n"), "google-translate"},
		{"translate rest", js("\"https://translation.googleapis.com/language/translate/v2\""), "google-translate"},
		{"translate rest v3", js("\"https://translate.googleapis.com/v3/projects/p:translateText\""), "google-translate"},
		{"documentai", one("a.py", "from google.cloud import documentai\n\nclient = documentai.DocumentProcessorServiceClient()\nclient.process_document(request=r)\n"), "google-documentai"},
		{"documentai rest", js("`https://${region}-documentai.googleapis.com/v1/x:process`"), "google-documentai"},
		{"dialogflow", one("a.py", "from google.cloud import dialogflow\n\nclient = dialogflow.SessionsClient()\nclient.detect_intent(request=r)\n"), "dialogflow"},
		{"dialogflow js", one("a.ts", "import { SessionsClient } from \"@google-cloud/dialogflow-cx\";\nconst c = new SessionsClient();\nawait c.detectIntent(r);\n"), "dialogflow"},
		{"rekognition", one("a.py", "import boto3\nclient = boto3.client(\"rekognition\")\nclient.detect_labels(Image=i)\n"), "rekognition"},
		{"rekognition js", one("a.ts", "import { RekognitionClient, DetectLabelsCommand } from \"@aws-sdk/client-rekognition\";\nconst c = new RekognitionClient({});\nawait c.send(new DetectLabelsCommand({ Image: i }));\n"), "rekognition"},
		{"roboflow", one("a.py", "from roboflow import Roboflow\n\nrf = Roboflow(api_key=key)\nrf.workspace().project(\"p\").version(1).model.predict(\"a.jpg\")\n"), "roboflow"},
		{"roboflow hosted", one("a.py", "from inference_sdk import InferenceHTTPClient\n\nc = InferenceHTTPClient(api_url=\"https://serverless.roboflow.com\", api_key=key)\nc.infer(img, model_id=\"m/1\")\n"), "roboflow"},

		{"roboflow on your own host", one("a.py", "from inference_sdk import InferenceHTTPClient\n\nc = InferenceHTTPClient(api_url=\"http://localhost:9001\", api_key=key)\nc.infer(img, model_id=\"m/1\")\n"), ""},
		{"free translate widget", js("\"https://translate.googleapis.com/translate_a/single\""), ""},
		{"another AWS service", one("a.py", "import boto3\nclient = boto3.client(\"s3\")\nclient.put_object(Bucket=\"rekognition\")\n"), ""},
		{"dependencies only", map[string]string{"requirements.txt": "google-cloud-translate\ngoogle-cloud-documentai\ngoogle-cloud-dialogflow\nroboflow\n", "package.json": "{\"dependencies\":{\"@aws-sdk/client-rekognition\":\"^3\"}}\n"}, ""},
		{"links", one("a.ts", "export const links = [\"https://app.roboflow.com/\", \"https://dialogflow.cloud.google.com/\"];\n"), ""},
	})
}
