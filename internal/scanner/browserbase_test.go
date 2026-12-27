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
