package scanner

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	stCode   = "Evidence in code"
	stPart   = "Partly from code: needs policy answer"
	stPolicy = "Needs policy answer"
	stNone   = "Not detected by scan: needs policy answer"
)

// personalData are the data categories that count as personal or sensitive.
var personalData = []string{"email addresses", "phone numbers", "health information", "government identifiers", "payment data", "HR / candidate data", "audio / transcripts", "images"}

// WriteQuestionnaire writes draft answers keyed by the AI questionnaire bank
// ids (AI-01..AI-80): every scan-answerable row, plus the scan+policy rows the
// code can partly answer.
func WriteQuestionnaire(out io.Writer, inv *Inventory) error {
	d := newDraft(inv)
	d.features()
	d.subprocessors()
	d.dataFlow()
	d.retention()
	d.regions()
	d.keys()
	d.controls()
	_, err := io.WriteString(out, d.String())
	return err
}

// draft collects the answers. The evidence that several answers use is read once.
type draft struct {
	inv    *Inventory
	subs   []Provider
	tier   map[string]string // provider -> tier: only providers called in code make a "yes" answer
	subIDs map[string]bool   // provider -> subprocessor
	qs     []qa

	calls, ftEv, toolEv []Finding // AI calls, fine-tuning uploads, tool use
	retr, unscoped      []Finding // vector store reads, and those without a tenant filter
}

func newDraft(inv *Inventory) *draft {
	d := &draft{inv: inv, subs: subprocessors(inv), tier: map[string]string{}, subIDs: map[string]bool{}}
	for _, p := range inv.Providers {
		d.tier[p.ID] = p.Tier
		d.subIDs[p.ID] = p.Subprocessor
	}
	d.calls = d.ev(ofKind("call"))
	d.ftEv = d.ev(withFlag("fine-tune-upload", "file-upload:fine-tune"))
	d.toolEv = d.ev(func(f Finding) bool {
		return hasFlag(f, "tool-calling", "no-approval") || f.Kind == "mcp" || f.Kind == "approval-gate" || f.Kind == "tool-definition"
	})
	d.retr = d.ev(func(f Finding) bool { return f.Kind == "call" && f.Purpose == "retrieval" })
	for _, r := range d.retr {
		if !contains(r.Flags, "tenant-scoped") {
			d.unscoped = append(d.unscoped, r)
		}
	}
	return d
}

func (d *draft) q(id, question, answer, status string, e []Finding) {
	d.qs = append(d.qs, qa{id, question, answer, status, e})
}

// names lists the providers called in code that keep accepts.
func (d *draft) names(keep func(Provider) bool) []string {
	var s []string
	for _, p := range d.inv.Providers {
		if p.Tier == TierCalled && keep(p) {
			s = append(s, p.Name)
		}
	}
	return s
}

// ev is the evidence keep accepts, without example code and vendors only mentioned.
func (d *draft) ev(keep func(Finding) bool) []Finding {
	return evidenceFor(d.inv, func(f Finding) bool {
		if f.Dev && !repoLevel[f.Kind] {
			return false
		}
		// Declared deps and env names stay (supply chain, key storage).
		if d.tier[f.Provider] == TierMentioned && f.Kind != "dependency" && f.Kind != "env" {
			return false
		}
		return keep(f)
	})
}

// per lists "name: values" for each subprocessor that has any.
func (d *draft) per(get func(Provider) []string) []string {
	var s []string
	for _, p := range d.subs {
		if v := get(p); len(v) > 0 {
			s = append(s, p.Name+": "+strings.Join(v, ", "))
		}
	}
	return s
}

func vendorKind(ks ...string) func(Provider) bool {
	return func(p Provider) bool { return contains(ks, p.Kind) }
}

func ofKind(ks ...string) func(Finding) bool {
	return func(f Finding) bool { return contains(ks, f.Kind) }
}

func withFlag(fl ...string) func(Finding) bool {
	return func(f Finding) bool { return hasFlag(f, fl...) }
}

func ofVendorKind(ks ...string) func(Finding) bool {
	return func(f Finding) bool { return f.Provider != "" && contains(ks, kindOf(f.Provider)) }
}

func either(found bool, yes, no string) string {
	if found {
		return yes
	}
	return no
}

func statusIf(found bool, ifFound string) string { return either(found, ifFound, stNone) }

// absent words a negative: the scan not matching a pattern is not proof.
func absent(what string) string {
	return "Not detected by the scan: " + what + ". The scan only recognizes known code patterns, so confirm before answering no."
}

func (d *draft) features() {
	var feats []string
	seen := map[string]bool{}
	for _, c := range d.calls {
		k := mdCode(c.File) + " (" + c.Purpose + ")"
		if !seen[k] {
			seen[k] = true
			feats = append(feats, k)
		}
	}
	d.q("AI-01", "Does your product use AI/ML or generative AI features? List each AI feature.",
		either(len(d.subs) > 0 || len(d.calls) > 0, "Yes. AI call sites by module: "+orNone(feats, "none recognized (providers are referenced, but no call shape was recognized)")+". Name each product feature in your own words.",
			absent("no AI provider or AI call")), statusIf(len(d.subs) > 0 || len(d.calls) > 0, stPart), d.calls)
	end := ""
	for _, p := range d.subs {
		end += either(len(p.Shutdowns) > 0, " "+shutdownText(p.Shutdowns), "")
	}
	d.q("AI-02", "Provide an inventory of AI systems/models used: provider, model name/version, purpose.",
		orNone(d.per(func(p Provider) []string {
			if p.Kind != "llm" {
				return nil
			}
			ep := "SDK default endpoint"
			if len(p.Endpoints) > 0 {
				ep = "endpoints " + strings.Join(p.Endpoints, ", ")
			}
			return []string{"models " + orNot(p.Models), "purpose " + strings.Join(p.Purposes, "; "), ep}
		}), absent("no AI model provider"))+either(end != "", "."+end, ""), statusIf(len(d.subs) > 0, stCode), d.ev(func(f Finding) bool { return f.Kind == "model" || (f.Kind == "call" && f.Model != "") }))
	d.q("AI-03", "Do you develop/train your own models, fine-tune third-party models, or only call third-party models via API?",
		either(len(d.ftEv) > 0, "The code creates fine-tuning jobs or uploads fine-tuning files (see evidence). State what data goes into them.",
			"Fine-tuning or training jobs: "+absent("none")+either(len(d.subs) > 0 || len(d.calls) > 0, " The models found are called through APIs.", ""))+either(len(d.names(vendorKind("self-hosted"))) > 0, " It also runs self-hosted models (see AI-06).", ""), stPart, d.ftEv)
	d.q("AI-05", "Do you use AI agents that can take actions (call tools/APIs, write data) on behalf of users?",
		either(len(d.toolEv) > 0, "Yes: the code defines tools, passes tool / function definitions or uses MCP (see evidence). Describe what each tool can change and the limits on it.",
			absent("no tool definitions, function calling or MCP")), statusIf(len(d.toolEv) > 0, stCode), d.toolEv)
	sh := d.names(vendorKind("self-hosted"))
	d.q("AI-06", "Do you use open-source models or self-hosted inference? Where are they hosted?",
		either(len(sh) > 0, "Yes: "+strings.Join(sh, ", ")+". State where these run (your cloud account and region).", absent("no self-hosted inference")), statusIf(len(sh) > 0, stCode), d.ev(ofVendorKind("self-hosted")))
}

func (d *draft) subprocessors() {
	anchors := d.ev(func(f Finding) bool {
		return f.Provider != "" && d.subIDs[f.Provider] && contains([]string{"import", "endpoint", "vendor-call", "dependency"}, f.Kind)
	})
	var check []string
	for _, p := range unconfirmed(d.inv) {
		check = append(check, unconfirmedLine(p))
	}
	checkTxt := either(len(check) > 0, " Found in code but not called in code, check each: "+strings.Join(check, "; ")+".", "")
	var ckNames []string
	for _, p := range customerKey(d.inv) {
		ckNames = append(ckNames, p.Name)
	}
	checkTxt += either(len(ckNames) > 0, " Providers customers connect with their own keys (their agreement, not your subprocessors): "+strings.Join(ckNames, "; ")+".", "")
	if hs := outboundHosts(d.inv); len(hs) > 0 {
		var h []string
		for _, f := range hs[:min(len(hs), 10)] {
			h = append(h, f.Match)
		}
		checkTxt += " Other hosts called from AI-related code (check whether they receive customer data): " + strings.Join(h, ", ") + "."
	}
	d.q("AI-08", "List all AI subprocessors (model/inference providers, AI vendors) that process customer data.",
		either(len(d.subs) > 0, strings.Join(d.names(func(p Provider) bool {
			return p.Subprocessor && vendorKind("llm", "web", "vector-db", "observability")(p)
		}), "; ")+". Add the legal entity and country for each; confirm nothing outside this repository sends data to AI vendors.",
			either(len(check) > 0, "No AI provider is called in product code.", absent("no AI subprocessor")))+checkTxt,
		either(len(d.subs) > 0, stCode, either(len(check) > 0, stPart, stNone)), anchors)
	gw := d.names(func(p Provider) bool {
		return contains([]string{"openrouter", "helicone", "litellm", "vercel-ai-gateway"}, p.ID)
	})
	routeEv := d.ev(func(f Finding) bool {
		return f.Kind == "routing" || contains([]string{"openrouter", "helicone", "litellm", "vercel-ai-gateway"}, f.Provider)
	})
	d.q("AI-09", "Do any AI subprocessors route requests to further providers (fourth parties, e.g. via gateways or routers)?",
		either(len(gw) > 0 || len(routeEv) > 0, "Gateways / routers / fallback chains found: "+orNone(gw, "fallback configuration only")+". A gateway forwards prompts to the upstream vendor of each model it routes to; list those vendors.",
			absent("no gateway, router or fallback list"))+cloudHosted(d.names(vendorKind("llm"))), statusIf(len(gw) > 0 || len(routeEv) > 0, stCode), routeEv)
	d.q("AI-10", "Do you notify customers before adding or changing AI subprocessors? How much notice?",
		"State your notice period. `diasso-scan --diff` lists AI providers added or removed since the previous run, so a change can be caught before release.", stPolicy, nil)
}

func (d *draft) dataFlow() {
	fields := d.ev(ofKind("prompt-field"))
	var fieldNames []string
	for _, f := range fields {
		fieldNames = addU(fieldNames, f.Match)
	}
	d.q("AI-14", "What customer data is sent to AI models (data categories/fields) for each feature?",
		"Fields interpolated into prompts: "+orNone(fieldNames, "none recognized")+". Categories guessed from names at call sites: "+orNone(d.per(func(p Provider) []string { return p.DataCategories }), "not inferable")+". Confirm against your data map.", stPart,
		d.ev(func(f Finding) bool { return f.Kind == "prompt-field" || (f.Kind == "call" && len(f.Data) > 0) }))
	var pii []string
	for _, p := range d.subs {
		for _, d := range p.DataCategories {
			if contains(personalData, d) {
				pii = addU(pii, d)
			}
		}
	}
	d.q("AI-15", "Is personal data (PII) or sensitive data sent to AI providers? Which categories?",
		either(len(pii) > 0, "Variable names at AI call sites suggest: "+strings.Join(pii, ", ")+". Free text typed by users can contain personal data too.",
			"No personal-data field names were recognized at AI call sites, but free text typed by users can still contain personal data."), stPart,
		d.ev(func(f Finding) bool {
			for _, d := range f.Data {
				if contains(personalData, d) {
					return true
				}
			}
			return false
		}))
	red := d.ev(ofKind("redaction"))
	d.q("AI-16", "Do you redact, mask or minimize data before sending it to AI models?",
		either(len(red) > 0, "Redaction / anonymization code was found in AI-related files (see evidence). Confirm it runs before every AI call listed in AI-01 and that it targets personal data, not only secrets.",
			absent("no redaction or anonymization step")), statusIf(len(red) > 0, stPart), red)
	d.q("AI-17", "Is data from one customer ever used in prompts or context for another customer (tenant isolation)?",
		either(len(d.retr) > 0, fmt.Sprintf("%d retrieval calls found; %d pass no tenant / namespace filter in the call itself (see evidence). Check those for tenant scoping elsewhere.", len(d.retr), len(d.unscoped)),
			absent("no retrieval from a hosted vector store")+" Context assembled from your own database needs a tenant-scoping review."), statusIf(len(d.retr) > 0, stPart), d.retr)
	vdb := d.names(vendorKind("vector-db"))
	d.q("AI-18", "Do you use retrieval (RAG)/vector stores? Where are embeddings stored and how are they protected?",
		either(len(vdb) > 0, "Vector stores: "+strings.Join(vdb, ", ")+". Self-hostable stores are subprocessors only on their cloud offering"+either(contains(vdb, byID["pgvector"].Name), "; pgvector runs inside your own Postgres.", "."),
			absent("no vector database (in-process stores such as FAISS are not detected)")), statusIf(len(vdb) > 0, stCode),
		d.ev(func(f Finding) bool {
			return ofVendorKind("vector-db")(f) || (f.Kind == "call" && f.Purpose == "embeddings")
		}))
}

// retention: training use, retention and prompt logs.
func (d *draft) retention() {
	d.q("AI-21", "Is customer data (inputs or outputs) used to train or improve your or your providers' models?",
		either(len(d.ftEv) > 0, "The code uploads data for fine-tuning (see AI-03). State whether customer data is included.",
			"Training or fine-tuning uploads: "+absent("none"))+
			either(len(flagSummary(d.subs, trainFlags)) > 0, " "+strings.Join(flagSummary(d.subs, trainFlags), "; ")+".", "")+" Whether each provider trains on API data is set by its terms and your account settings, which code cannot show.", stPart, d.ftEv)
	fb := d.ev(withFlag("feedback-to-vendor"))
	d.q("AI-23", "Do you use customer feedback (thumbs up/down, edits) on AI outputs? Is it shared with providers?",
		either(len(fb) > 0, "Feedback is sent to an AI vendor (see evidence).", absent("no call that sends feedback to an AI vendor")), statusIf(len(fb) > 0, stCode), fb)
	d.q("AI-25", "How long do AI providers retain prompts and outputs? Do you use zero data retention (ZDR)?",
		"Retention-related requests in code: "+orNone(flagSummary(d.subs, retentionFlags), "none detected")+". Code shows what was requested, not what the vendor kept; ZDR is an account-level agreement, so answer from your contracts.", stPart,
		d.ev(func(f Finding) bool {
			return hasFlag(f, retentionFlags...) || keptModel(f.Model) || f.Kind == "model" && keptModel(f.Match)
		}))
	plEv := d.ev(func(f Finding) bool { return f.Kind == "prompt-logging" || ofVendorKind("observability")(f) })
	obs := d.names(vendorKind("observability"))
	d.q("AI-27", "Do you log full prompts and responses? Where, for how long, and who can access them?",
		either(len(d.ev(func(f Finding) bool { return f.Kind == "prompt-logging" && !contains(f.Flags, "trace") })) > 0, "Some logger calls include prompt, message or completion variables (see evidence). ", "Logger calls that include prompt or output variables: not detected by the scan. ")+
			either(len(d.ev(func(f Finding) bool { return f.Kind == "prompt-logging" && contains(f.Flags, "trace") })) > 0, "Prompts or outputs are put on trace spans or AI telemetry (see evidence). ", "")+
			either(len(obs) > 0, "LLM tracing vendors that receive prompts and outputs: "+strings.Join(obs, ", ")+". ", "")+
			either(len(flagSummary(d.subs, traceFlags)) > 0, "Settings for that text in code: "+strings.Join(flagSummary(d.subs, traceFlags), "; ")+". Check that they cover every client and are on in production. ", "")+"State log retention and access.", stPart, plEv)
}

func (d *draft) regions() {
	d.q("AI-29", "In which regions are AI requests processed? Can you guarantee data residency (e.g. EU)?",
		"Regions set in code: "+orNone(d.per(func(p Provider) []string { return p.Regions }), "none detected")+". Endpoints in code: "+orNone(d.per(func(p Provider) []string { return p.Endpoints }), "none (SDK defaults)")+". Providers without a region in code use their default processing locations (often the US); check each provider's data residency terms.", stPart,
		d.ev(func(f Finding) bool { return f.Region != "" || f.Kind == "endpoint" }))
}

func (d *draft) keys() {
	envs := d.ev(func(f Finding) bool {
		return f.Kind == "env" && (strings.Contains(f.Match, "KEY") || strings.Contains(f.Match, "TOKEN"))
	})
	keys := d.ev(ofKind("hardcoded-key"))
	sm := d.ev(ofKind("secret-manager"))
	var dbk []Finding // key-named DB columns count only in a repo that uses an AI vendor
	for _, p := range d.inv.Providers {
		if p.Kind != "framework" && p.Kind != "self-hosted" && !IsLocal(p.ID) {
			// One row per column: an ORM schema (.prisma, models.py) before the SQL
			// migrations generated from it (QA: trigger.dev listed apiKey twice).
			all := d.ev(ofKind("db-key-column"))
			sort.SliceStable(all, func(a, b int) bool {
				return !strings.HasSuffix(all[a].File, ".sql") && strings.HasSuffix(all[b].File, ".sql")
			})
			seen := map[string]bool{}
			for _, f := range all {
				if col, _, _ := strings.Cut(f.Match, " "); !seen[col] {
					seen[col] = true
					dbk = append(dbk, f)
				}
			}
			break
		}
	}
	dbText := ""
	if len(dbk) > 0 {
		var at []string
		for _, f := range dbk[:min(len(dbk), 8)] {
			at = append(at, fmt.Sprintf("`%s:%d` %s", f.File, f.Line, f.Match))
		}
		dbText = fmt.Sprintf("; provider key stored in a database column (plain field), %d column(s): %s. Confirm these are encrypted at rest and who can read them", len(dbk), strings.Join(at, ", "))
	}
	d.q("AI-32", "How are AI provider API keys stored, scoped, and rotated?",
		fmt.Sprintf("Keys are read from %d environment-variable references; %s; %s%s. Rotation and per-environment scoping need a policy answer.", len(envs),
			either(len(sm) > 0, "secret-manager calls found", "no secret-manager call detected"),
			either(len(keys) > 0, fmt.Sprintf("%d provider-format key literals are hard-coded (values not shown; rotate them)", len(keys)), "no hard-coded provider key detected"), dbText), stPart,
		append(append(append(keys, dbk...), sm...), envs...))
}

// controls: output handling, permissions, review and switches.
func (d *draft) controls() {
	sinks := d.ev(ofKind("unsafe-output-sink"))
	d.q("AI-35", "How do you validate or sanitize AI outputs before they are displayed or acted on (insecure output handling)?",
		either(len(sinks) > 0, "Raw-HTML or code-execution sinks appear in AI-related files (see evidence); check whether model output reaches them.",
			absent("no raw-HTML rendering or code-execution sink in AI-related files (UI files that render output elsewhere are not traced)")), statusIf(len(sinks) > 0, stPart), sinks)
	d.q("AI-36", "Can AI features access data or systems beyond the requesting user's permissions?",
		either(len(d.toolEv) > 0, "Models can use tools (see AI-05); check each tool runs with the requesting user's permissions.", "Tool use: "+absent("none"))+
			either(len(d.retr) > 0, fmt.Sprintf(" %d of %d retrieval calls show no tenant filter in the call (see AI-17).", len(d.unscoped), len(d.retr)), ""), statusIf(len(d.toolEv) > 0 || len(d.retr) > 0, stPart), append(append([]Finding{}, d.toolEv...), d.unscoped...))
	deps := d.ev(func(f Finding) bool { return f.Kind == "dependency" })
	d.q("AI-39", "Are AI libraries/SDKs and models tracked for vulnerabilities (AI supply chain)?",
		fmt.Sprintf("%d AI SDK dependency declarations; lockfiles: %s; dependency updater config: %s.", len(deps),
			either(len(d.ev(ofKind("lockfile"))) > 0, "yes", "none found"), either(len(d.ev(ofKind("dependency-updater"))) > 0, "yes", "none found (it may be configured outside the repo)")), stPart,
		d.ev(ofKind("dependency", "lockfile", "dependency-updater")))
	mcp := d.ev(ofKind("mcp"))
	d.q("AI-40", "Do you use third-party plugins, MCP servers or connectors in the product's AI features?",
		either(len(mcp) > 0, "MCP use was found (see evidence). List each MCP server and who operates it.", absent("no MCP client, server or plugin configuration")), statusIf(len(mcp) > 0, stCode), mcp)
	audit := d.ev(func(f Finding) bool { return f.Kind == "audit-log" || hasFlag(f, "end-user-id") })
	d.q("AI-42", "Are AI actions and decisions logged in a way that is auditable and attributable to a user?",
		either(len(audit) > 0, "Audit calls or end-user ids appear at AI call sites (see evidence).", absent("no audit-log call or end-user id in AI-related code")), statusIf(len(audit) > 0, stPart), audit)
	gates := d.ev(ofKind("approval-gate"))
	d.q("AI-56", "Is human review required before AI output is used or sent externally?",
		either(len(gates) > 0, "Approval / human-in-the-loop checks exist in code (see evidence). ", "Approval steps: not detected by the scan. ")+"Whether output is auto-sent is not traced; describe the workflow.", statusIf(len(gates) > 0, stPart), gates)
	ks := d.ev(ofKind("kill-switch"))
	d.q("AI-61", "Can you disable AI features or a specific provider quickly in an emergency (kill switch)?",
		either(len(ks) > 0, "AI enable/disable flags exist (see evidence). State who can flip them and how fast it takes effect.", absent("no AI feature flag or kill switch (a flag service outside the code would not show)")), statusIf(len(ks) > 0, stCode), ks)
	co := d.ev(ofKind("codeowners"))
	d.q("AI-72", "Is AI-generated code reviewed before it reaches production?",
		either(len(co) > 0, "A CODEOWNERS file exists. ", "No CODEOWNERS file found. ")+"Branch protection and required reviews are repository settings, not code; confirm them in GitHub.", stPart, co)
	d.q("AI-75", "Are destructive or high-impact agent actions gated by human approval?",
		either(len(d.toolEv) == 0, "Tool use: "+absent("none"), either(len(d.ev(withFlag("no-approval"))) > 0, "Some MCP tools are configured with require_approval \"never\" (see evidence).", "Tools exist; approval checks found: "+fmt.Sprint(len(gates))+". Review each write/delete tool.")), statusIf(len(d.toolEv) > 0, stPart),
		append(d.ev(withFlag("no-approval")), gates...))
	files := d.ev(withFlag("file-or-image-input", "file-upload", "file-upload:vision", "file-upload:user_data", "file-upload:assistants"))
	d.q("AI-76", "Do AI features process attachments, images or files? Which formats and where?",
		either(len(files) > 0, "Yes: files or images are sent to AI providers at the call sites in the evidence.", absent("no file or image input to AI calls")), statusIf(len(files) > 0, stCode), files)
	sp := d.ev(ofKind("system-prompt"))
	d.q("AI-78", "Are system prompts and AI configuration protected from disclosure or tampering?",
		either(len(sp) > 0, "System prompts are defined in source code (see evidence), so changes go through code review.", "System prompts in code: not detected by the scan; prompts may be loaded from a database or files.")+" Describe who can change prompts in production.", stPart, sp)
	cons := d.ev(ofKind("consumer-endpoint"))
	d.q("AI-80", "Do you use AI providers' consumer endpoints or free tiers anywhere in production?",
		either(len(cons) > 0, "Consumer (non-API) endpoints or unofficial clients were found (see evidence); these are not covered by API data terms.", "Consumer endpoints: not detected by the scan.")+" Whether a free API tier is used is a billing setting; some free tiers have different data-use terms.", stPart, cons)
}

// String renders the draft as markdown.
func (d *draft) String() string {
	var w strings.Builder
	header(&w, d.inv, "AI questionnaire draft")
	w.WriteString("Question ids follow the Diasso AI questionnaire bank. Rows not listed here need a policy document or a human answer. Answers use only providers called in product code (a client built or a request made); the others are listed at the end.\n\n")
	for _, x := range d.qs {
		if x.status == stNone && undetermined(d.inv) {
			x.answer = notDetermined
		}
		fmt.Fprintf(&w, "## %s. %s\n\n**Draft answer:** %s\n\n**Status:** %s\n\n", x.id, x.q, x.answer, x.status)
		if len(x.ev) > 0 {
			w.WriteString("**Evidence:**\n\n")
			writeEvidence(&w, d.inv, x.ev, 10)
			w.WriteString("\n")
		}
	}
	writeUnconfirmed(&w, d.inv)
	return w.String()
}
