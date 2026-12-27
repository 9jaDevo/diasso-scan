# Diasso Scan plugin for Claude

A skill plus our hosted connector (https://mcp.diasso.dev/mcp). You don't need an account.

Ask Claude things like:

- Which AI vendors does https://github.com/mckaywrigley/chatbot-ui send data to?
- How long does OpenAI keep API data, and does it train on it?
- Draft an AI subprocessor table for OpenAI, Anthropic and Pinecone.

The repo URL or provider names you ask about are sent to our server. We log the tool name and those arguments for 7 days. Your IP address isn't in the log: https://diasso.dev/privacy.html#connector

The connector scans public repos only. For private code, use the scanner in this repository. It runs on your machine.

MIT licensed. Questions: hello@diasso.dev
