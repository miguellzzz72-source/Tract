# Tract website

The site, in two languages. Portuguese, for whoever runs a business: `/`, `/precos/`, `/privacidade/` and the 404 page. English, for whoever reads the code: `/en/`, `/pricing/`, `/start/` and `/try/`. Next.js with a static export, plain CSS and GSAP. No backend, no analytics, no environment variables.

`BRIEF.md` holds the content rules and `DESIGN.md` the visual ones. Read both before changing copy or layout.

## Run

Needs Node 20.9 or later.

```bash
npm install
npm run dev        # http://localhost:3000
```

The first build downloads the two fonts from Google and stores them in the site. Visitors never contact Google.

The documentation (`/docs/`) is Markdown in `content/docs/`. Its three blocks (`:::abas`, `:::passos`, `:::nota`) are explained in `lib/docs/parse.ts`. The reference pages come from `../openapi/tract.yaml` and `../sdk/gen/operations.txt`; what each call does is written in `lib/docs/says.ts`, and a call without a sentence there stays out. Each page is also plain text, at `/docs/md/`.

If the site looks still, the system is asking for less motion (on Windows, Settings, Ease of Access, Display, "Show animations"). The Animations switch in the footer and the phone menu overrides it and is remembered in that browser.

## Check and build

```bash
npm run lint
npm run typecheck
npm run build      # writes the site to out/
npx serve out      # look at the real export
```

`postbuild` renames a few prefetch files that Next writes to the wrong place on Windows. On Linux and macOS it changes nothing.

## Before publishing

1. Set the final domain in `site.config.ts` (`url`). Canonical links, the share image, `robots.txt` and `sitemap.xml` are built from it. `public/llms.txt` names it too, by hand.
2. Set `appUrl` in the same file to the address of the hosted app. **Entrar** and **Criar conta** point there. Sign-up only works while that server has `TRACT_BILLING_SIGNUP_ENABLED=true`; without it the app says that sign-up is closed. `preview` says that the app is a free test version; turn it off together with `TRACT_CONSOLE_PREVIEW`, and update `public/llms.txt` by hand.
3. Check the repository link and the contact email in the same file.
4. Run the build again.

## Deploy

Upload the contents of `out/` to any static host (Cloudflare Pages, Netlify, S3 with a CDN, nginx). Build command `npm run build`, output folder `out`, project root `website`.

- Serve `404.html` with status 404 for unknown addresses. Most hosts do this on their own.
- Addresses end in a slash and map to `index.html` in a folder.
- Files under `_next/static/` have a hash in their name and can be cached for a year. Do not cache the HTML for long.
- The site expects to live at the root of a domain. A subfolder needs `basePath` in `next.config.ts` and a prefix on the share images.

## Where things are

| Path | What it holds |
|---|---|
| `site.config.ts` | domain, app address, links, routes |
| `lib/shell.ts` | the bar, menu and footer in each language |
| `components/pt`, `lib/sample-pt.ts` | the Portuguese pages and their sample lines |
| `lib/sample-proof.ts` | the two files that open the Portuguese home; both sides must add up to the same |
| `public/telas` | photographs of the app, one for a wide screen and one for a phone |
| `components/shell` | the document around every page; each language has its own root layout |
| `public/llms.txt` | what an AI assistant needs to help somebody use Tract, with the spreadsheet model |
| `lib/plans.ts` | prices and the estimate, a copy of `../billing/plans.go` |
| `lib/sample-day.ts`, `lib/sample-findings.ts` | the illustrative data |
| `components/home/examples.ts`, `components/start/commands.ts` | every command and API example |
| `components/hero`, `components/story` | the two animated scenes |
| `components/architecture/parts.ts`, `components/integrations/providers.ts` | what the two diagrams claim about the code |
| `lib/motion-script.ts`, `lib/motion-preference.ts` | whether the page moves: system setting, or the visitor's stored choice |
| `public/og.png` | the share image, a 1200 by 630 capture of the closed hero; `og-pt.png` is the end of the Portuguese scene |

When a price, a route, a CLI flag or a connector changes in the product, update `lib/plans.ts`, the two example files and the two diagram files by hand. Nothing checks them automatically.

## The /try/ page

`app/try` and `components/try` are the page; the engine renders the report from `../reconciliation/report_template.html`, which carries the same look.

Its engine is not committed. Build it before `npm run build`, with Go installed:

```sh
sh scripts/build-wasm.sh
```
