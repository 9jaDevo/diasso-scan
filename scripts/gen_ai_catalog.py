"""Regenerate internal/scanner/catalog_hosts.json and catalog_models.json from the models.dev catalog (MIT, github.com/anomalyco/models.dev).
Usage: python3 -I scripts/gen_ai_catalog.py [api.json]   (default: download https://models.dev/api.json)
Hosts: only providers with an `api` base URL, host -> {id, name}. Models: ids sold by their own maker, id -> family in rules.go. Run weekly and open a PR with the diff.
ponytail: exact host only; a provider whose base URL is per-tenant (no `api`) is left to rules.go."""
import json, os, sys, urllib.request
from urllib.parse import urlparse
src = sys.argv[1] if len(sys.argv) > 1 else None
# models.dev answers 403 to urllib's default User-Agent.
req = urllib.request.Request("https://models.dev/api.json", headers={"User-Agent": "diasso-scan-catalog/1 (+https://github.com/diasso-dev/diasso-scan)"})
data = json.load(open(src)) if src else json.load(urllib.request.urlopen(req, timeout=60))
GENERIC = {"github.com", "gitlab.com", "api.github.com", "localhost", "127.0.0.1"}  # hosts that name a platform, not a model vendor
out = {}
for pid, p in sorted(data.items()):
    h = (urlparse(p.get("api") or "").hostname or "").lower()
    if h and h not in GENERIC and "${" not in (p.get("api") or "") and h not in out:
        out[h] = {"id": pid, "name": p.get("name") or pid}
dst = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "internal", "scanner", "catalog_hosts.json")
json.dump(out, open(dst, "w"), indent=0, sort_keys=True)
print(len(out), "hosts ->", dst)

# models.dev provider -> family name in rules.go. Makers only: a reseller's list says nothing about who made a model.
MAKERS = {"openai": "openai", "anthropic": "anthropic", "google": "google", "mistral": "mistral", "xai": "xai", "cohere": "cohere", "perplexity": "perplexity",
          "deepseek": "deepseek", "zai": "zhipu", "moonshotai": "moonshot", "minimax": "minimax", "alibaba": "dashscope"}
missing = [m for m in MAKERS if not data.get(m, {}).get("models")]
if missing:
    sys.exit("models.dev no longer lists: " + ", ".join(missing))
models = {}
for maker, fam in MAKERS.items():
    for m in data[maker]["models"]:
        if "-" in m and "/" not in m:  # "sonar" or "o3" alone is a plain word
            models.setdefault(m, "open" if m.startswith("gemma") else fam)  # gemma: weights anyone can run
dst = os.path.join(os.path.dirname(dst), "catalog_models.json")
json.dump(models, open(dst, "w"), indent=0, sort_keys=True)
print(len(models), "models ->", dst)
