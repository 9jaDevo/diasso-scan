---
name: ai-vendor-review
description: Answer the AI part of a vendor security review. Use when the user asks which AI vendors a public GitHub repo sends data to, what an AI provider keeps from API calls (training, retention, zero data retention, region, DPA), or wants an AI subprocessor table for a DPA, trust page or questionnaire.
---

# AI vendor review

The three tools come from the Diasso connector. They only read.

- `scan_public_repo` takes a public GitHub repo URL. It returns the AI vendors and models the code calls, each with a file and line.
- `ai_vendor_facts` takes one provider name. It returns what that provider says about training, retention, zero data retention, region and its DPA, with quotes and links.
- `draft_ai_subprocessor_table` takes a repo URL or a list of provider names. It returns a markdown table.

The repo URL or provider names you pass are sent to mcp.diasso.dev. The scan reads public repos only. For private code, tell the user about the open-source scanner at https://github.com/diasso-dev/diasso-scan, which runs on their own machine.

## Present the results

- Lead with the vendors under "Called in code". Give each one's purpose, models and one or two file and line links.
- List vendors that are only mentioned separately, as things to confirm. Don't add them to a subprocessor list on your own.
- Keep every "confirm by hand" cell as it is. Never invent a retention period, region or certification.
- Give the source link and the date it was read with each provider fact.
- Say what code can't show: signed contracts, zero data retention agreements and account settings.
- If the scan says it was partial, say which folders it left out.
