# Tract website

The marketing site: `/`, `/pricing/`, `/start/` and a 404 page. Next.js with a static export, plain CSS and GSAP. No backend, no analytics, no environment variables.

`BRIEF.md` holds the content rules and `DESIGN.md` the visual ones. Read both before changing copy or layout.

## Run

Needs Node 20.9 or later.

```bash
npm install
npm run dev        # http://localhost:3000
```

The first build downloads the two fonts from Google and stores them in the site. Visitors never contact Google.

If the site looks still, the system is asking for less motion (on Windows, Settings, Ease of Access, Display, "Show animations"). The Animations switch in the bar and footer overrides it and is remembered in that browser.

## Check and build

```bash
npm run lint
npm run typecheck
npm run build      # writes the site to out/
npx serve out      # look at the real export
```

`postbuild` renames a few prefetch files that Next writes to the wrong place on Windows. On Linux and macOS it changes nothing.

## Before publishing

1. Set the final domain in `site.config.ts` (`url`). It is a placeholder, and canonical links, the share image, `robots.txt` and `sitemap.xml` are built from it.
2. Check the repository link and the contact email in the same file.
3. Run the build again.

## Deploy

Upload the contents of `out/` to any static host (Cloudflare Pages, Netlify, S3 with a CDN, nginx). Build command `npm run build`, output folder `out`, project root `website`.

- Serve `404.html` with status 404 for unknown addresses. Most hosts do this on their own.
- Addresses end in a slash and map to `index.html` in a folder.
- Files under `_next/static/` have a hash in their name and can be cached for a year. Do not cache the HTML for long.
- The site expects to live at the root of a domain. A subfolder needs `basePath` in `next.config.ts` and a prefix on `/og.png`.

## Where things are

| Path | What it holds |
|---|---|
| `site.config.ts` | domain, links, routes |
| `lib/plans.ts` | prices and the estimate, a copy of `../billing/plans.go` |
| `lib/sample-day.ts`, `lib/sample-findings.ts` | the illustrative data |
| `components/home/examples.ts`, `components/start/commands.ts` | every command and API example |
| `components/hero`, `components/story` | the two animated scenes |
| `components/architecture/parts.ts`, `components/integrations/providers.ts` | what the two diagrams claim about the code |
| `lib/motion-script.ts`, `lib/motion-preference.ts` | whether the page moves: system setting, or the visitor's stored choice |
| `public/og.png` | the share image, a 1200 by 630 capture of the closed hero |

When a price, a route, a CLI flag or a connector changes in the product, update `lib/plans.ts`, the two example files and the two diagram files by hand. Nothing checks them automatically.

## The /try/ page

Its engine is not committed. Build it before `npm run build`, with Go installed:

```sh
sh scripts/build-wasm.sh
```

## The /demo/ pages

`/demo/cobranca/` and `/demo/estorno/` are single files in Portuguese, sent as links and kept out of search. Do not edit them by hand. Change `../demo/agent-audit/` and run:

```sh
node ../demo/agent-audit/build.mjs
```
