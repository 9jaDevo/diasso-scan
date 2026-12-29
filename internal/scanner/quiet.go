package scanner

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Prompt copies nobody names in the code: a tracing vendor switched off, and
// Sentry's newer SDKs, which record prompts by default.

var langsmithSwitchRe = regexp.MustCompile(`\b(?:LANGSMITH_TRACING(?:_V2)?|LANGCHAIN_TRACING_V2)["']?\]?\s*[:=]\s*["']?(?i:(false|0|no|off)|true|1|yes|on)\b`)

// langsmithOff: the file sets LangSmith's tracing switch to false and never to
// true. A key next to it sends nothing then.
func langsmithOff(lines []string) bool {
	off := false
	for i, l := range lines {
		if !strings.Contains(l, "_TRACING") {
			continue
		}
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "#") || strings.HasPrefix(t, "//") {
			continue
		}
		m := langsmithSwitchRe.FindStringSubmatch(l)
		if m == nil {
			m = langsmithSwitchRe.FindStringSubmatch(k8sEnv(lines, i))
		}
		if m != nil && m[1] == "" {
			return false
		}
		off = off || m != nil
	}
	return off
}

var (
	// The first version number after the package name; "<3" and "!=3" say nothing
	// about what is installed.
	sentryNpmRe  = regexp.MustCompile(`"@sentry/(?:node|nextjs|nestjs|bun|remix|sveltekit|nuxt|astro|aws-serverless|google-cloud-serverless)"\s*:\s*"[~^>=v ]*(\d+)`)
	sentryPipRe  = regexp.MustCompile(`(?i)\bsentry[-_]sdk(?:\[[^\]]*\])?["']?\s*[=~^>{("']+\s*(?:version\s*=\s*)?["'~^>= ]*(\d+)`)
	sentryInitRe = regexp.MustCompile(`\b(?:sentry_sdk|Sentry)\.init\(`)
	// The rate's value, up to the next option.
	sentryRateRe = regexp.MustCompile(`\btraces_?[sS]ample(?:r|_rate|Rate)\s*[:=]\s*((?:[^\n]*[(?]\s*\n)*[^\n]*?)(?:,\s*(?:\w+\s*[:=]|\.\.\.|\*\*|\n)|\n|[)}]*$)`)
	sentryNumRe  = regexp.MustCompile(`(?:^|[^\w.])(\d+(?:\.\d*)?|\.\d+)(?:$|[^\w.])`)
	sentryZeroRe = regexp.MustCompile(`^(?:None|undefined|null|[fF]alse)\b`)
	// Data collection set by hand (it may turn the prompts off), and an option
	// the Python SDK 3 refuses, so another version is installed.
	sentrySetRe = regexp.MustCompile(`\bdata_?[cC]ollection\b|\bsend_default_pii\b`)
	// Options we can't see, integrations taken out (or told to skip the text: one library's setting, so not proof for all), or a filter that may drop the prompts.
	sentryOpenRe = regexp.MustCompile(`\.\.\.\s*[\w(]|\*\*\s*\w|\bbefore_?[sS]end_?(?:[tT]ransaction|[sS]pan)\b|\bdisabled_integrations\b|\bregisterEsmLoaderHooks\b|\bintegrations\s*:\s*(?:function\b|\w+\s*=>|\([^)]*\)\s*=>)`)
)

var (
	jsCommentRe   = regexp.MustCompile(`(?m)(^|[\s,{(\[])//.*$`)
	sentryWebRe   = regexp.MustCompile(`["']@sentry/(?:browser|react|react-native|vue|svelte|angular|solid|electron|capacitor)["']`)
	pyCommentRe   = regexp.MustCompile(`(?m)(^|\s)#.*$`)
	sentryBareRe  = regexp.MustCompile(`\b(?:auto_enabling_|default_)integrations\s*=\s*False\b|\bdefaultIntegrations\s*:\s*false\b`)
	sentryBlockRe = regexp.MustCompile(`\bdataCollection\s*:\s*\{|\bdata_collection\s*=\s*\{`)
)

// sentrySet: this init sets data collection in a way that may turn the prompts
// off, or loads no integration by itself. An object written out without genAI /
// gen_ai leaves the prompts on (run on @sentry/node 11.29.0, sentry-sdk 3.1.0).
func sentrySet(w string) bool {
	if sentryBareRe.MatchString(w) {
		return true
	}
	if loc := sentryBlockRe.FindStringIndex(w); loc != nil {
		b := window(strings.Split(w[loc[1]-1:], "\n"), 0, 0)
		return !strings.HasSuffix(b, "}") || strings.Contains(b, "genAI") || strings.Contains(b, "gen_ai") || strings.Contains(b, "...") || strings.Contains(b, "**")
	}
	return sentrySetRe.MatchString(w)
}

// sentryDefault finds the two facts sentryAuto joins: the SDK's major version
// in a manifest, and an init with tracing on that leaves prompt recording at
// its default (sentrySet).
func sentryDefault(kind string, line string, lines []string, i int) (fact, lang string) {
	if !strings.Contains(line, "entry") {
		return "", ""
	}
	since, m := 0, []string(nil)
	switch kind {
	case "npm":
		since, lang, m = 11, "js", sentryNpmRe.FindStringSubmatch(line)
	case "pip":
		since, lang, m = 3, "py", sentryPipRe.FindStringSubmatch(line)
	case "js", "py":
		loc := sentryInitRe.FindStringIndex(line)
		if loc == nil {
			return "", ""
		}
		w := window(lines, i, loc[1]-1)
		if kind == "js" {
			if slices.ContainsFunc(lines, sentryWebRe.MatchString) {
				return "", "" // the browser's SDK: the AI calls are not made there
			}
			w = jsCommentRe.ReplaceAllString(w, "$1")
		} else {
			w = pyCommentRe.ReplaceAllString(w, "$1")
		}
		r := sentryRateRe.FindStringSubmatch(w)
		if r == nil || sentryZeroRe.MatchString(r[1]) || sentrySet(w) {
			return "", ""
		}
		nums, on := sentryNumRe.FindAllStringSubmatch(r[1], -1), false
		for _, n := range nums {
			v, _ := strconv.ParseFloat(n[1], 64)
			on = on || v > 0
		}
		switch {
		case len(nums) > 0 && !on:
			return "", ""
		case !on || sentryOpenRe.MatchString(w), inputsOff.MatchString(w) && outputsOff.MatchString(w):
			return "sentry-maybe", kind
		}
		return "sentry-init", kind
	}
	if m == nil {
		return "", ""
	}
	if v, _ := strconv.Atoi(m[1]); v < since {
		return "sentry-old", lang
	}
	return "sentry-new", lang
}

var (
	telemetryRe  = regexp.MustCompile(`\b(?:experimental_)?telemetry\b(\s*:\s*\{)?`)
	telemetryOff = regexp.MustCompile(`\bisEnabled\s*:\s*false\b`)
	inputsOff    = regexp.MustCompile(`\brecordInputs\s*:\s*false\b`)
	outputsOff   = regexp.MustCompile(`\brecordOutputs\s*:\s*false\b`)
)

// aiSDKTelemetry: what one Vercel AI SDK call says about telemetry. Sentry 11
// records the call unless it is switched off or leaves out both the prompt and
// the answer (run on ai 5, 6 and 7, 2026-12-28).
func aiSDKTelemetry(w string) string {
	m := telemetryRe.FindStringSubmatchIndex(w)
	switch {
	case m == nil:
		return "aisdk-open"
	case m[2] < 0 || strings.Contains(w[m[1]:], "..."):
		return "aisdk-maybe" // set somewhere else
	case telemetryOff.MatchString(w[m[1]:]), inputsOff.MatchString(w[m[1]:]) && outputsOff.MatchString(w[m[1]:]):
		return "aisdk-shut"
	}
	return "aisdk-open"
}

// sentryHooks: the AI libraries the SDK instruments without being asked
// (_AUTO_ENABLING_INTEGRATIONS in sentry-sdk 3.0.0, getTracingIntegrations in
// @sentry/node 11.29.0), by provider id.
var sentryHooks = map[string]map[string]bool{
	"py": {"openai": true, "anthropic": true, "google-gemini": true, "langchain": true, "cohere": true},
	"js": {"openai": true, "anthropic": true, "google-gemini": true, "langchain": true, "mistral": true, "groq": true, "together": true},
}

// sentryAuto turns those facts into a Sentry row when product code of the same
// language also imports a library the SDK hooks, or calls the Vercel AI SDK.
// An @ai-sdk/ package is hooked through those calls, so it counts by itself
// only where none was found (an agent class). ponytail: versions are read
// repo-wide per language, and one older version anywhere means no claim; per
// package (packageDir) is the upgrade for monorepos.
func sentryAuto(all []Finding) []Finding {
	has := map[string]bool{}
	for _, f := range all {
		switch {
		case f.Dev:
		case f.Kind == "sentry-new" || f.Kind == "sentry-old":
			has[f.Kind+f.Match] = true
		case strings.HasPrefix(f.Kind, "aisdk-"):
			has[f.Kind], has["aisdk"] = true, true
		case f.Kind == "import":
			// google.generativeai, Google's old Python library, is not hooked.
			if k := fileKind(f.File); sentryHooks[k][f.Provider] && !strings.Contains(f.Match, "generativeai") {
				if strings.HasPrefix(f.Match, "@ai-sdk/") {
					k = "sdk-import"
				}
				has["ai"+k] = true
			}
		}
	}
	sure := has["aijs"] || has["aisdk-open"] || has["aisdk-import"] && !has["aisdk"]
	has["aijs"] = sure || has["aisdk-maybe"]
	kept := all[:0]
	for _, f := range all {
		switch f.Kind {
		case "sentry-new", "sentry-old", "aisdk-open", "aisdk-maybe", "aisdk-shut":
			continue
		case "sentry-init", "sentry-maybe":
			k, maybe := f.Match, f.Kind == "sentry-maybe" || f.Match == "js" && !sure
			// sentry.client.config.ts, instrumentation-client.ts: the browser's own SDK.
			// sentry.edge.config.ts: Sentry does not trace AI calls on the Edge runtime.
			base := strings.ToLower(path.Base(f.File))
			browser := k == "js" && (strings.Contains(base, "client") || strings.Contains(base, "sentry.edge."))
			if f.Dev || browser || !has["sentry-new"+k] || has["sentry-old"+k] || !has["ai"+k] {
				continue
			}
			f.Kind, f.Provider, f.Match = "vendor-call", "sentry-ai", "Sentry.init with tracing (SDK 11+ records prompts by default)"
			if k == "py" {
				f.Match = "sentry_sdk.init with tracing (SDK 3+ records prompts by default)"
			}
			if maybe { // names the vendor, proves no copy: "confirm by hand"
				f.Kind = "config-key"
			}
		}
		kept = append(kept, f)
	}
	return kept
}

var (
	hideEnvRe = regexp.MustCompile(`(?:(?:environ|process\.env)(?:\.|\[["']|\.setdefault\(["'])|^\s*(?:-\s*)?(?:export\s+|ENV\s+(?:.*\s)?)?["']?)` +
		`(?:((?:LANGSMITH|LANGCHAIN)_HIDE_|OPENINFERENCE_HIDE_)(IN|OUT)PUTS|TRACELOOP_TRACE_CONTENT)["']?\]?(\s*[:=,]\s*["']?)([Tt]rue|TRUE|[Ff]alse|FALSE|1|[Yy]es)\b["']?(\s*(?:if\b|\?))?`)
	posthogHideRe  = hinted(`\bprivacy_mode\s*=\s*True\b|\bprivacyMode\s*:\s*true\b`)
	langfuseCtorRe = hinted(`\b(?:Langfuse|LangfuseSpanProcessor)\(`)
	maskArgRe      = regexp.MustCompile(`\bmask(?:_otel_spans)?\s*(?:[,}]|[=:]\s*([\w(]+))`)
	maskCallRe     = hinted(`\b(?:(set_masking_function|setMaskingFunction)|hooks\.add_anonymizer)\(\s*([\w(]+)`)
)

// traceText: this line sets a tracing vendor's own option for leaving the
// prompt text out. The values are the ones the SDKs took when run
// (lab/tracing-test): LangSmith wants exactly "true", Phoenix takes any case,
// and neither takes 1 or yes. ponytail: TRACELOOP_TRACE_CONTENT=0 works in Python and
// not in JavaScript, so it says nothing here.
func traceText(kind, line string, lines []string, i int) (prov string, flags []string) {
	both := []string{"trace-inputs-hidden", "trace-outputs-hidden"}
	code := kind == "py" || kind == "js"
	if strings.Contains(line, "_HIDE_") || strings.Contains(line, "_TRACE_CONTENT") {
		if pair := k8sEnv(lines, i); pair != "" {
			line = pair
		}
		m := hideEnvRe.FindStringSubmatch(line)
		switch v := ""; {
		case m == nil || m[5] != "" || code && !strings.Contains(line, "env") && !strings.Contains(m[0], `": "`):
			return "", nil
		case m[1] == "": // TRACELOOP_TRACE_CONTENT
			if strings.EqualFold(m[4], "false") {
				return "traceloop", both
			}
		default:
			prov, v = "langsmith", m[4]
			if strings.HasPrefix(m[1], "OPENINFERENCE") || !code && strings.HasSuffix(m[3], ": ") {
				v = strings.ToLower(v) // Phoenix, or an unquoted YAML boolean
			}
			if strings.HasPrefix(m[1], "OPENINFERENCE") {
				prov = "arize-phoenix"
			}
			switch {
			case strings.EqualFold(v, "false"):
				return "", nil
			case v != "true":
				return prov, []string{"trace-hide-ignored"}
			}
			return prov, []string{"trace-" + strings.ToLower(m[2]) + "puts-hidden"}
		}
		return "", nil
	}
	if !code {
		return "", nil
	}
	set := func(v string) bool { return v != "None" && v != "null" && v != "undefined" }
	if posthogHideRe.MatchString(posthogHideRe.in(line, "")) && strings.Contains(strings.ToLower(strings.Join(lines, "\n")), "posthog") {
		return "posthog-ai", both
	}
	if loc := langfuseCtorRe.FindStringIndex(langfuseCtorRe.in(line, "")); loc != nil {
		if m := maskArgRe.FindStringSubmatch(window(lines, i, loc[1]-1)); m != nil && set(m[1]) {
			return "langfuse", []string{"trace-mask"}
		}
	}
	if m := maskCallRe.FindStringSubmatch(maskCallRe.in(line, "")); m != nil && set(m[2]) {
		if m[1] == "" {
			return "opik", []string{"trace-mask"}
		}
		return "braintrust", []string{"trace-mask"}
	}
	return "", nil
}

var mipRe = hinted("(?i)\\bmip_?opt_?out\\b[\"'`]?\\]?\\s*(?::\\s*(?:bool|Optional\\[bool\\]|bool\\s*\\|\\s*None)\\s*=|[:=,])\\s*[\"'`]?(\\$\\{|[\\w.]+)")

// mipOptOut: this line sets Deepgram's per-request training opt-out. Only a
// literal true is one; false and a type say nothing, and any other value comes
// from somewhere else.
func mipOptOut(line, low string) string {
	m := mipRe.FindStringSubmatch(mipRe.in(line, low))
	if m == nil {
		return ""
	}
	switch strings.ToLower(m[1]) {
	case "true":
		return "train-opt-out"
	case "false", "none", "null", "undefined", "bool", "boolean", "optional", "str", "string":
		return ""
	}
	return "train-opt-out-var"
}

// zdrOwner: the vendor that reads the zero-retention setting on line i, ""
// when it is none we know (the app's own plan field). OpenRouter takes zdr and
// data_collection inside its provider object, Vercel's AI Gateway
// zeroDataRetention inside gateway, Firecrawl the same name in a scrape call.
// OpenAI and Anthropic grant it per account and have no request option.
func zdrOwner(lines []string, i int) string {
	l := strings.ToLower(lines[i])
	near := strings.ToLower(strings.Join(lines[max(0, i-6):i+1], "\n"))
	switch short := !strings.Contains(l, "retention"); {
	case strings.Contains(l, "data_collection"), short && strings.Contains(near, "provider"):
		return "openrouter"
	case short:
		return ""
	case strings.Contains(near, "gateway"):
		return "vercel-ai-gateway"
	case strings.Contains(strings.ToLower(strings.Join(lines, "\n")), "firecrawl"):
		return "firecrawl"
	}
	return ""
}
