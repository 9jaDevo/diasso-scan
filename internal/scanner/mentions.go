package scanner

import (
	"strings"
	"sync"
)

// mentionNames: every package and env name in the table, for MentionsVendor.
var mentionNames = sync.OnceValue(func() map[string]bool {
	m := map[string]bool{"id:11434": true} // Ollama's port
	for _, p := range providers {
		m["id:"+p.ID] = !plainWord[p.ID]
		for _, l := range [][]string{p.Py, p.NPM, p.Go, p.Env} {
			for _, s := range l {
				m[s] = true
			}
		}
	}
	return m
})

// plainWord: vendor ids that are also ordinary words in code and comments.
var plainWord = map[string]bool{"avian": true, "bing": true, "brave": true, "cursor": true, "forge": true, "haystack": true, "inception": true, "inference": true, "linkup": true, "local": true, "maritime": true, "modal": true, "parallel": true, "replicate": true, "runway": true, "spider": true, "stability": true, "together": true, "unstructured": true, "upstage": true, "v0": true, "writer": true, "yi": true, "you": true}

// MentionsVendor reports whether a file names a vendor in the table: an
// imported or quoted package, an env name, an API host, or the vendor's name. One cheap pass over
// the text, for the hosted scan to choose which files to read when a repo is
// too big to read whole; it decides nothing about a finding.
// The repo's own name does not count: in langgenius/dify every file says dify.
func MentionsVendor(text, repo string) bool {
	names, own, prev := mentionNames(), strings.ToLower(repo), ""
	for i := 0; i < len(text); {
		if !mentionByte(text[i]) {
			i++
			continue
		}
		j := i + 1
		for j < len(text) && mentionByte(text[j]) {
			j++
		}
		w := text[i:j]
		quoted := i > 0 && (text[i-1] == '"' || text[i-1] == '\'' || text[i-1] == '`')
		if strings.HasPrefix(w, "//") || quoted && w[0] != '.' && strings.Count(w, ".") > 1 {
			h, _, _ := strings.Cut(strings.TrimLeft(w, "/"), "/")
			if id, _ := matchHost(strings.ToLower(h)); id != "" {
				return true
			}
		}
		first := strings.ToLower(w)
		if c := strings.IndexAny(first, "/._-"); c >= 0 {
			first = first[:c]
		}
		if first != own && names["id:"+first] {
			return true
		}
		if quoted || prev == "import" || prev == "from" || strings.Contains(w, "_") {
			// openai/resources/chat and google.genai.types count as openai and google.genai
			for s := w; s != ""; s = s[:max(0, strings.LastIndexAny(s, "/."))] {
				if s != own && names[s] {
					return true
				}
			}
		}
		prev, i = w, j
	}
	return false
}

func mentionByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.' || c == '/' || c == '@'
}
