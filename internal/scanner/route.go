package scanner

import (
	"regexp"
	"strings"
)

// Where a client really sends, when the class name alone says otherwise: an
// SDK of one vendor switched to another cloud or address (v0.5.19, after the
// "OpenAI models on Bedrock" report). Each rule here moves a client only on a
// literal in the repo; a setting made on the server is not visible.

// claudeCode is the defEP of a Claude Agent SDK run: CLAUDE_CODE_USE_BEDROCK /
// CLAUDE_CODE_USE_VERTEX or ANTHROPIC_BASE_URL says where it goes.
const claudeCode = "claude-code"

var (
	// cloudSwitchRe: a setting that moves an SDK to a cloud, switched on.
	// CLAUDE_CODE_USE_FOUNDRY is left out: Anthropic runs those models itself.
	cloudSwitchRe = hinted(`\b(CLAUDE_CODE_USE_BEDROCK|CLAUDE_CODE_USE_VERTEX|GOOGLE_GENAI_USE_VERTEXAI)\b["'\])]*\s*[,:=]?[ =]*["']?(?:1|true|True|TRUE)\b`)
	cloudSwitch   = map[string][2]string{
		"CLAUDE_CODE_USE_BEDROCK":   {claudeCode, "bedrock"},
		"CLAUDE_CODE_USE_VERTEX":    {claudeCode, "google-vertex"},
		"GOOGLE_GENAI_USE_VERTEXAI": {"google-gemini", "google-vertex"},
	}
	// compareRe: the setting is tested, not set (x.CLAUDE_CODE_USE_BEDROCK === "1").
	compareRe = regexp.MustCompile(`["'\])]*\s*(?:[=!]==?|\bis\b|\bin\b)`)
	condRe    = regexp.MustCompile(`^\s*(?:\}\s*)?(?:if|elif|else|case|when|switch|match|try|except|catch)\b`)
	// k8sEnvRe: a Kubernetes env entry, its value on the next line.
	k8sNameRe  = regexp.MustCompile(`^\s*-?\s*name:\s*["']?([A-Z][A-Z0-9_]+)["']?\s*$`)
	k8sValueRe = regexp.MustCompile(`^\s*value:\s*(\S.*)$`)

	cloudClassRe = regexp.MustCompile(`^(?:Async)?(?:\w*(Bedrock)\w*|\w*(Azure)\w*|\w*(Vertex|GoogleCloud|GCP)\w*|(Sagemaker|SageMaker)\w*|(Oci|OCI)\w*)$`)
	// multiCloudSDK: makers whose own SDK ships client classes for the clouds
	// (cohere.BedrockClientV2, MistralAzure, AI21VertexClient).
	multiCloudSDK = map[string]bool{"cohere": true, "mistral": true, "ai21": true}
	// goGenaiHelperRe: google.golang.org/genai functions that build a value.
	goGenaiHelperRe = regexp.MustCompile(`^(?:Text|Ptr|New(?:Content|Part|ModelContent|UserContent)\w*)$`)
	openaiAzureRe   = regexp.MustCompile(`\bopenai\.api_type\s*=\s*["']azure`)
	azureTypeRe     = regexp.MustCompile(`\bapi_type["']?\s*(?:=>|[:=])\s*(?::azure\b|["']azure)`)
	heliconeRe      = regexp.MustCompile(`https?://(oai|anthropic)\.(?:helicone\.ai|hconeai\.com)`)
	spreadArgRe     = regexp.MustCompile(`(?:\*\*|\.\.\.)\s*([A-Za-z_$][\w$]*)\s*[,)}]|^\(\s*([A-Za-z_$][\w$]*)\s*\)`)
	goBaseOptRe     = regexp.MustCompile(`\boption\.WithBaseURL\(\s*(\w+|"[^"]*")\s*\)`)
	goAssignRe      = regexp.MustCompile(`^\s*(?:var\s+)?(\w+)\s*(?::=|=)\s*$`)
	liteProviderRe  = regexp.MustCompile(`\bcustom_llm_provider\s*=\s*["'](\w+)["']`)
	gatewayModelRe  = regexp.MustCompile("\\bmodel\\s*:\\s*[\"'`][a-z][\\w-]*/[\\w.:-]+[\"'`]")
	springBaseRe    = regexp.MustCompile(`^spring\.ai\.(openai|anthropic)\.(?:chat\.)?base-?url$`)
	clientNameRe    = regexp.MustCompile(`Client|^Mistral`)
	cloudClientRe   = regexp.MustCompile(`\b(?:New|Async)?\w*(?:Bedrock|Azure|Vertex|Sagemaker|Oci)Client\w*\(|\bMistral(?:Azure|GoogleCloud|GCP)\(`)
	rsAzureRe       = regexp.MustCompile(`\bAzureConfig\s*::`)
)

// cloudClass: the cloud a client class is named for, or "".
func cloudClass(name string) string {
	m := cloudClassRe.FindStringSubmatch(name)
	if m == nil || name[0] < 'A' || name[0] > 'Z' {
		return ""
	}
	for k, id := range []string{"bedrock", "azure-openai", "google-vertex", "sagemaker", "oci-genai"} {
		if m[k+1] != "" {
			return id
		}
	}
	return ""
}

// cloudAliases: OpenAI / Anthropic cloud client classes imported under another
// name: "from openai import AzureOpenAI as OpenAI" is an Azure client.
func cloudAliases(kind string, lines []string, sdk map[string]string) map[string]string {
	if kind != "py" && kind != "js" {
		return nil
	}
	if kind == "js" {
		lines = joinJSImports(lines)
	}
	var out map[string]string
	for _, l := range lines {
		if !strings.Contains(l, " as ") || !strings.Contains(l, "import") {
			continue
		}
		for _, m := range importAsRe.FindAllStringSubmatch(l, -1) {
			if id := cloudClass(m[1]); id != "" && m[1] != m[2] && redirectCtor[m[1]] && sdk[m[2]] != "" {
				if out == nil {
					out = map[string]string{}
				}
				out[m[2]] = id
			}
		}
	}
	return out
}

// switchedOn: line i turns a cloud setting on. In code, only when nothing on
// the line or right above it makes that conditional: a switch behind an "if"
// is a choice the app offers, not where it always sends.
func switchedOn(code bool, line string, lines []string, i int) (sdk, to string, ok bool) {
	loc := cloudSwitchRe.FindStringSubmatchIndex(cloudSwitchRe.in(line, ""))
	if loc == nil {
		return
	}
	pre := line[:loc[0]]
	if code {
		if c := compareRe.FindStringIndex(line[loc[3]:]); c != nil && c[0] == 0 || strings.ContainsAny(pre, "?") || strings.Contains(pre, "&&") || condRe.MatchString(line) {
			return
		}
		ind := indentOf(line)
		for k := i - 1; k >= 0 && k >= i-15 && ind > 0; k-- {
			if strings.TrimSpace(lines[k]) == "" || indentOf(lines[k]) >= ind {
				continue
			}
			if condRe.MatchString(lines[k]) || strings.HasSuffix(strings.TrimSpace(lines[k]), "? {") || strings.Contains(lines[k], "&& {") {
				return
			}
			ind = indentOf(lines[k])
		}
	}
	s := cloudSwitch[line[loc[2]:loc[3]]]
	return s[0], s[1], true
}

func indentOf(s string) int { return len(s) - len(strings.TrimLeft(s, " \t")) }

// k8sEnv joins a Kubernetes "- name: X" / "value: y" pair into "X: y".
func k8sEnv(lines []string, i int) string {
	if m := k8sNameRe.FindStringSubmatch(lines[i]); m != nil && i+1 < len(lines) {
		if v := k8sValueRe.FindStringSubmatch(lines[i+1]); v != nil {
			return m[1] + ": " + v[1]
		}
	}
	return ""
}

// spreadArgs adds to a constructor's argument text the object this file builds
// for it: cfg = {"base_url": ...}; OpenAI(**cfg), new OpenAI(options).
func spreadArgs(w string, lines []string) string {
	for _, m := range spreadArgRe.FindAllStringSubmatch(w, -1) {
		set := regexp.MustCompile(`^\s*(?:export\s+)?(?:(?:const|let|var)\s+)?` + regexp.QuoteMeta(m[1]+m[2]) + `\s*(?::\s*[^=]+)?=\s*(?:dict\(|\{)`)
		for i, l := range lines {
			if loc := set.FindStringIndex(l); loc != nil {
				w += "\n" + window(lines, i, loc[1]-1)
				break
			}
		}
	}
	return w
}

// moduleBase: the address the legacy openai module is set to in this file
// (openai.api_base = "...", openai.api_type = "azure"), as a constructor
// argument; "" when the module keeps OpenAI's own.
func moduleBase(lines []string) string {
	base := ""
	for _, l := range lines {
		if openaiAzureRe.MatchString(l) {
			return `base_url="/openai/v1"` // baseURL reads Azure's path as Azure with its host from config
		}
		if loc := openaiModBaseRe.FindStringIndex(l); loc != nil {
			if base != "" {
				return "" // set twice: which one a call uses is not known
			}
			base = "base_url=" + l[loc[1]:]
		}
	}
	if host, _, set, _ := baseURL(base); !set || host == "" {
		return ""
	}
	return base
}

// goBase: the base URL a Go OpenAI / Anthropic client is given: an option in
// its arguments (option.WithBaseURL("...")), or, for go-openai, the BaseURL
// field of the config built on this line. A name is looked up in the file.
func goBase(opts, last, pre string, lines []string) string {
	v := ""
	if m := goBaseOptRe.FindStringSubmatch(opts); m != nil {
		v = m[1]
	} else if a := goAssignRe.FindStringSubmatch(pre); a != nil && last == "DefaultConfig" {
		set := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(a[1]) + `\.BaseURL\s*=\s*(\w+|"[^"]*")\s*$`)
		for i, l := range lines {
			if m := set.FindStringSubmatch(l); m != nil {
				if i > 0 && condRe.MatchString(lines[i-1]) {
					return "" // if base != "" { cfg.BaseURL = base }
				}
				v = m[1]
			}
		}
	}
	if v == "" || v[0] == '"' {
		if v == "" {
			return ""
		}
		return "base_url=" + v
	}
	return constBase("base_url="+v+")", lines)
}
