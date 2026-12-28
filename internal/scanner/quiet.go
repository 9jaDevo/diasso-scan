package scanner

import (
	"path"
	"regexp"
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
	// Options we can't see, integrations taken out, or a filter that may drop the prompts.
	sentryOpenRe = regexp.MustCompile(`\.\.\.\s*[\w(]|\*\*\s*\w|\bbefore_?[sS]end_?(?:[tT]ransaction|[sS]pan)\b|\bdisabled_integrations\b|\bregisterEsmLoaderHooks\b|\bintegrations\s*:\s*(?:function\b|\w+\s*=>|\([^)]*\)\s*=>)`)
)

// sentryDefault finds the two facts sentryAuto joins: the SDK's major version
// in a manifest, and an init with tracing on that leaves data collection at
// its default. An init that sets data collection is left alone: the setting
// may turn the prompts off.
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
		r := sentryRateRe.FindStringSubmatch(w)
		if r == nil || sentryZeroRe.MatchString(r[1]) || sentrySetRe.MatchString(w) {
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
		case !on || sentryOpenRe.MatchString(w):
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

// sentryHooks: the AI libraries the SDK instruments without being asked
// (_AUTO_ENABLING_INTEGRATIONS in sentry-sdk 3.0.0, getTracingIntegrations in
// @sentry/node 11.29.0), by provider id.
var sentryHooks = map[string]map[string]bool{
	"py": {"openai": true, "anthropic": true, "google-gemini": true, "langchain": true, "cohere": true},
	"js": {"openai": true, "anthropic": true, "google-gemini": true, "langchain": true, "mistral": true, "groq": true, "together": true},
}

// sentryAuto turns those facts into a Sentry row when product code of the same
// language also imports a library the SDK hooks. ponytail: versions are read
// repo-wide per language, and one older version anywhere means no claim; per
// package (packageDir) is the upgrade for monorepos.
func sentryAuto(all []Finding) []Finding {
	has := map[string]bool{}
	for _, f := range all {
		switch {
		case f.Dev:
		case f.Kind == "sentry-new" || f.Kind == "sentry-old":
			has[f.Kind+f.Match] = true
		case f.Kind == "import":
			// google.generativeai, Google's old Python library, is not hooked.
			if k := fileKind(f.File); sentryHooks[k][f.Provider] && !strings.Contains(f.Match, "generativeai") {
				has["ai"+k] = true
			}
		}
	}
	kept := all[:0]
	for _, f := range all {
		switch f.Kind {
		case "sentry-new", "sentry-old":
			continue
		case "sentry-init", "sentry-maybe":
			k, maybe := f.Match, f.Kind == "sentry-maybe"
			// sentry.client.config.ts, instrumentation-client.ts: the browser's own SDK.
			browser := k == "js" && strings.Contains(strings.ToLower(path.Base(f.File)), "client")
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
