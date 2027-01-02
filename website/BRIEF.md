# Tract website — build brief

A brand-new marketing website for Tract, in `website/`. Ignore any previous website.
Quality bar: Stripe, Linear, Ramp, Apple product pages, AbacatePay, Cluely (principles only, never their layouts or assets).

## Stack
Next.js (App Router) + TypeScript, **static export** (`output: "export"`), plain CSS with design tokens (CSS Modules), GSAP + ScrollTrigger (`@gsap/react`) for complex motion, CSS for simple transitions. No other animation library, no UI kit, no Tailwind, no backend, no analytics. Self-hosted fonts via `next/font`. Components under 300 lines.

## Brand
From `../assets/banner.png` (look at it): pure/near black, warm off-white, silver-grey; a white folded-ribbon mark (two stacked rhombic bands) next to the lowercase wordmark "tract". Tagline: "Financial infrastructure. Built for scale." Recreate the mark as inline SVG.
At most one restrained accent, with a job (e.g. flagging a divergence). No purple-blue gradients, no neon, no green-fintech look, no glassmorphism, no identical card grids. Typography is art-directed and carries the page.

## Language and copy
Two audiences, two languages, and they do not share a page.

- **Portuguese** (`/`, `/precos/`, `/privacidade/`): somebody who runs a shop or closes the books and does not program. Plain words: extrato, venda, tarifa, planilha. Never "ledger", "matching", "API", "self-hosted" or a finding's internal name. Every page offers **Criar conta** and **Entrar**.
- **English** (`/en/`, `/pilot/`, `/pricing/`, `/start/`, `/try/`): developers and founders of fintechs and marketplaces outside Brazil. They run it on their own machines and agree the price by email, so reais never appear as the price for them. Professional, concise, technically credible. Banned: "revolutionize", "next-generation", "seamless", "unlock", "ultimate".

Sample data is BRL and must be visibly labelled "Illustrative data" or "Dados inventados".

## Product truth (source of truth: `../README.md`, `../openapi/tract.yaml`, the Go code)
Positioning: reconciliation for marketplaces and payment service providers, on a double-entry ledger.

Available (on `main`):
- Ingest: CSV, TSV, JSON, OFX, XLSX, XLS upload; pull connectors AbacatePay, Stripe, Mercado Pago, Pagar.me, Asaas; push; webhooks that trigger a pull.
- Matching with an explanation per pair (signals: amount, reference, date, description, group); states matched / review / ambiguous; typed findings (missing_in_ledger, orphan_in_ledger, ambiguous_match, amount_mismatch, date_mismatch).
- Resolution prepares a balanced adjustment draft and never posts it. Daily close is an immutable signed snapshot with who declared and which API key authenticated.
- Any API that answers a GET with JSON, with the key in a header: it suggests the fields, the pages and the period, and shows a preview before anything is stored. Not OAuth sign-in, and not APIs that only answer a POST.
- The cause of a difference, worked out from the rows with no model: proved, likely or not given. Accuracy was measured on invented months only, and every sentence about it has to say so.
- Scheduled daily pull and match; notification by webhook/Slack when something needs attention.
- Ledger: big-integer money, immutable history, optional SHA-256 hash chain verifiable with `tract verify-chain`, unique reference (no double posting), inflight (authorize/capture), scheduled transactions.
- Durable workflow engine with journal, retry, compensation; YAML financial DSL; visual studio at `/studio`.
- `tract reconcile statement ledger`: offline CLI, no database; same engine compiles to WebAssembly.
- HTTP API, API keys with `resource:action` scopes, Prometheus, OpenTelemetry, read-only MCP server, and the hosted one an account connects to Claude or ChatGPT (any Claude plan; ChatGPT only Business, Enterprise and Edu).
- Billing code: plans, usage metering, Paddle checkout, offline Ed25519 licences.

- Hosted app in Portuguese: sign-up, 14 days of Pro without a card, users and roles, two-step sign-in, corporate sign-in (OIDC), activity log, plans paid by Pix one period at a time. Each account sees only its own reconciliation data.
- Fee check against the PSP contract.
- The owner of an account downloads everything it has as spreadsheets, on any plan.
- Notice of the day: at 8 in the morning of Brazil, on the phone or browser of who turns it on, only when something was reconciled. Web Push, sealed end to end. On an iPhone the app has to be on the home screen.

NOT available, never imply it: automatic or recurring charges, boleto or card checkout, a native mobile app, reading the bank directly (the person uploads the statement), certifications (SOC 2, PCI, ISO), customers, testimonials, usage numbers, uptime, benchmarks. Tract does not move or hold money.

Verify every API example against the OpenAPI file or README before using it.

## Licence (important)
Business Source License 1.1. It is **not open source**: never write "open source". Say "source-available". Free for development, testing and evaluation, and for production up to 300 statement lines and 300 ledger transactions a month if not offered as a service; **beyond that, production requires a commercial licence**; converts to Apache 2.0 on 2030-12-07.

## Pricing (from `../billing/plans.go`, BRL)
Free R$0, 300 statement lines/month · Starter R$497/month or R$4,970/year, 5,000 lines, R$0.05 per extra line · Pro R$1,497/month or R$14,970/year, 50,000 lines, R$0.03 per extra line · Enterprise on request, unlimited.
Present two paths side by side: **Self-hosted (source-available)** — read, run and evaluate the code; free in production within the limit above. **Commercial** — the plans above, arranged by contact. The hosted app has its own prices page, `/precos/`, with the same plans.

## Links (only these external ones)
Repository https://github.com/miguellzzz72-source/Tract · licence/sales email j4633705@gmail.com. Keep both in one `site.config.ts`. Install path: `git clone` + `go build -buildvcs=false -o tract ./cmd` (do not point to Releases).

## Pages
- `/` (Portuguese): the claim beside the mark made of paper, the scroll scene that proves it, the app in three steps, the five things it finds, the cause with its proof, a question to Claude and a request that tidies a spreadsheet, what keeps the money safe, plans, a strip for developers, the last call.
- `/precos/`: the plans with a way in, a calculator by lines of statement, and plain questions.
- `/privacidade/`: what is kept, why and where. Every sentence must be true of the running service. Update it with the hosting.
- `/status/`: whether the hosted app answers now, and how each of the last 90 days went, from visits every five minutes. It shows what was measured and never promises an availability.
- `/docs/`: the documentation in Portuguese, for whoever writes the code. Text in `content/docs/`, the list of pages in `lib/docs/nav.ts`. Every example was run against a real server; run it again when you change one.
- `/en/`: hero, problem, how it works (scroll story), capabilities, developers, integrations, self-hosted and commercial, final CTA.
- `/artigos/` and `/en/articles/`: real problems with measurements and code, the same article in both languages (`content/articles/`, pairs in `lib/articles.ts`). Publish only what was measured or happened here, and say how it was measured. Search first: an article must not present as ours what another project already reported.
- `/pilot/` (English): two weeks beside the system a company already has. It is the way in for a company abroad.
- `/pricing/`, `/start/`, `/try/` (English). `/try/?sample` opens with the sample reconciled.
- `404`, in Portuguese.

## Quality floor
Works at 360, 390, 430, 768, 1024, 1440, 1920 px with no horizontal overflow; mobile designed, not shrunk. Semantic HTML, keyboard accessible, visible focus, AA contrast, touch targets >= 44px. `prefers-reduced-motion` gives a complete static version. Content readable without JavaScript. No scroll hijacking; pin only where it tells the story. Metadata, Open Graph, favicon. `npm run build` and `npm run lint` and `tsc --noEmit` clean, no console errors.

## Repository rules
Only create or change files inside `website/`. The working tree has unrelated files: do not touch them. No git commands that change state: no commit, branch, push.
