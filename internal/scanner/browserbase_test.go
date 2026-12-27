package scanner

import "testing"

func TestBrowserbaseDetection(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"node", map[string]string{
			"package.json": `{"dependencies":{"@browserbasehq/sdk":"^2.6.0"}}`,
			"index.ts":     "import Browserbase from '@browserbasehq/sdk';\nconst client = new Browserbase({ apiKey: process.env.BROWSERBASE_API_KEY });\nconst session = await client.sessions.create({ projectId: 'your_project_id' });\nconsole.log(session.id);\n",
		}, TierCalled},
		{"python", map[string]string{
			"requirements.txt": "browserbase\n",
			"app.py":           "from browserbase import Browserbase\nclient = Browserbase()\nsession = client.sessions.create(project_id='your_project_id')\n",
		}, TierCalled},
		{"direct API", map[string]string{
			"app.ts": "export const session = fetch('https://api.browserbase.com/v1/sessions', {method: 'POST'});\n",
		}, TierCalled},
		{"direct CDP (Node)", map[string]string{
			"app.ts": "import { chromium } from 'playwright';\nconst browser = await chromium.connectOverCDP('wss://connect.browserbase.com/v1/sessions/test-session');\n",
		}, TierCalled},
		{"direct CDP (Python)", map[string]string{
			"app.py": "from playwright.sync_api import sync_playwright\nwith sync_playwright() as p:\n    browser = p.chromium.connect_over_cdp('wss://connect.browserbase.com/v1/sessions/test-session')\n",
		}, TierCalled},
		{"direct WebSocket", map[string]string{
			"app.ts": "const ws = new WebSocket('wss://connect.browserbase.com/v1/sessions/test-session');\n",
		}, TierCalled},
		{"CDP host mention", map[string]string{
			"app.ts": "const HOSTS = ['wss://connect.browserbase.com/v1/sessions/test-session'];\n",
		}, TierMentioned},
		{"unrelated CDP host", map[string]string{
			"app.ts": "import { chromium } from 'playwright';\nconst browser = await chromium.connectOverCDP('wss://connect.browserbase.com.other-vendor.net/v1/sessions/test-session');\n",
		}, ""},
		{"dependency only", map[string]string{
			"package.json": `{"dependencies":{"@browserbasehq/sdk":"^2.6.0"}}`,
		}, TierMentioned},
		{"unrelated package", map[string]string{
			"package.json": `{"dependencies":{"@browserbasehq/sdk-other":"^1.0.0"}}`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"browserbase": tc.want})
		})
	}
}
