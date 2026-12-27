package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Reports go to customers and into CI artifacts. A key inside a URL (query,
// path, user part) must not reach any of them, and a file name stays inside
// its code span. All values are fakes.
func TestURLSecretsStayOutOfReports(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"config/mcp_servers.json": `{"mcpServers":{"tavily":{"url":"https://mcp.tavily.com/mcp/?tavilyApiKey=FAKEquery1"},
"zap":{"url":"https://mcp.zapier.com/api/mcp/s/FAKEpath2/mcp"},
"own":{"url":"https://user:FAKEpass3@example.net/mcp"}}}`,
		"app.py": "from openai import OpenAI\nimport requests\n" +
			"a = OpenAI(base_url=\"https://FAKEtoken4@example.com/v1\")\n" +
			"b = OpenAI(base_url='https://FAKE.user5:pw@example.com/v1')\n" +
			"requests.post(\"https://FAKE.user6:FAKEpass7@example.org/v1/chat/completions\", json={\"messages\": m})\n" +
			"url = \"https://mcp.tavily.com/mcp/?tavilyApiKey=FAKEquery8\"\n",
		"app.ts": "import OpenAI from 'openai'\nconst c = new OpenAI({ baseURL: `https://FAKEtoken9@example.com/v1` })\n",
	} {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	inv, err := Scan(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := WriteAll(dir, out, inv); err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	if err := WriteCycloneDX(&all, inv); err != nil {
		t.Fatal(err)
	}
	es, _ := os.ReadDir(out)
	for _, e := range es {
		b, _ := os.ReadFile(filepath.Join(out, e.Name()))
		all.Write(b)
	}
	got := all.String()
	if i := strings.Index(strings.ToLower(got), "fake"); i >= 0 {
		t.Errorf("a URL secret reached a report: ...%s...", got[max(0, i-60):min(len(got), i+60)])
	}
	for _, want := range []string{"mcp.tavily.com", "example.com", "example.org"} {
		if !strings.Contains(got, want) {
			t.Errorf("host %s missing from the reports", want)
		}
	}
	inv.Truncated = []string{"a`\n::error::x`.py: skipped, larger than 512 KB"}
	for _, s := range SizeSkipped(inv, 5) {
		if strings.Contains(s, "\n") {
			t.Errorf("raw line break in %q", s)
		}
	}
}
