---
version: alpha
name: Tract
description: Two papers with the same total, taken apart until the line that does not match stands out.
colors:
  black: "#000000"
  paper: "#F5F4F1"
  statement: "#FFFFFF"
  ledger: "#1B1D1F"
  carbon: "#131415"
  mist: "#DCDDDD"
  steel: "#94979C"
  silver: "#C5C7CA"
  slate: "#4C4F54"
  flag: "#F5C342"
typography:
  hero:
    fontFamily: Mona Sans
    fontSize: clamp(2.75rem, 1.35rem + 4.5vw, 5.375rem)
    fontWeight: 560
    lineHeight: 0.92
    letterSpacing: -0.05em
  heading:
    fontFamily: Mona Sans
    fontSize: clamp(2.125rem, 1.45rem + 2.7vw, 3.75rem)
    fontWeight: 560
    lineHeight: 1.02
    letterSpacing: -0.03em
  lead:
    fontFamily: Mona Sans
    fontSize: clamp(1.125rem, 1.05rem + 0.35vw, 1.3125rem)
    fontWeight: 400
    lineHeight: 1.45
  body:
    fontFamily: Mona Sans
    fontSize: 1.0625rem
    fontWeight: 400
    lineHeight: 1.55
rounded:
  control: 0.625rem 0.125rem
  figure: 1.125rem 0.1875rem
  sheet: 2rem 0.25rem
spacing:
  sm: 0.5rem
  md: 1rem
  lg: 2rem
  xl: 4.5rem
  section: clamp(5rem, 3rem + 6.5vw, 9rem)
components:
  button-solid:
    backgroundColor: "{colors.paper}"
    textColor: "{colors.black}"
    rounded: "{rounded.control}"
  line-without-pair:
    backgroundColor: "{colors.flag}"
    textColor: "{colors.black}"
---

# Tract website design system

Binding rules on content are in `BRIEF.md`. This file covers how things look and move. The front matter follows the [DESIGN.md format](https://github.com/google-labs-code/design.md); `styles/tokens.css` is what the code reads, so change both.

## Idea

The mark is two bands folded toward each other. The site treats them as the two sides of a reconciliation: **paper is the statement, graphite is the ledger, silver is what binds them.** Every visual is built from lines of a statement, not from icons or abstract shapes. Spend new ideas on that material before inventing another.

The app uses the same two papers: a person drops the bank's file on the white one and the sales on the dark one (`console/src/ui/Papers.jsx`). What the site shows is what they find inside.

## Colour (`styles/tokens.css`)

- `--black` ground, `--paper` statement and text on black, `--carbon` ledger, `--mist` light ground, `--silver` / `--steel` metal, `--slate` secondary text on light.
- `--flag` marks a line that does not reconcile (or an entry that fails verification), and nothing else. Never a button, link, icon, highlight or decoration. Text on it is black.
- Silver gradients belong to the strap (the closed state) only.
- Set `data-ground="black | mist | paper"` on a section (`<Section ground>` does it). Inside, use the roles: `--ink`, `--ink-2`, `--line`, `--action`. Do not hardcode greys.
- The Portuguese home is **one sheet of paper between two blacks**: black for the claim and its proof, then a single continuous sheet for everything that explains, then black for the last call. On the sheet only space and a ruled line separate sections, and one dark island (the assistant) breaks it. Do not go back to a new colour for each block. The English one alternates: it runs black, paper, mist, black, mist, paper, black, mist, black. `data-ground="carbon"` is for code and figures inside a section, never for a section.

## Type

One family, Mona Sans. Its **width axis sets the role**:

| Role | Width | Weight | Use |
|---|---|---|---|
| Display | `--w-display` 110% | 560 | h1 to h3, large figures |
| Text | `--w-text` 100% | 400 / 500 | body, labels |
| Entry | `--w-entry` 84% | 520 / 600 | statement and ledger rows only |

- Martian Mono at 75% width (`<code>`, `<pre>`) is for code, raw files and API identifiers such as `missing_in_ledger`. Not for labels or prices.
- Scale: `--t-hero`, `--t-1` (section heading), `--t-2`, `--t-3`, `--t-lead`, `--t-body`, `--t-small`, `--t-fine`. Nothing below `--t-fine` outside the illustrations.
- Columns of money and dates use the `.num` class (tabular figures, slashed zero). A single large figure uses proportional figures.
- Sentence case. No label above a heading, no all caps, no single highlighted word, no arrows on links. Use a true minus sign (−) for amounts.

## Shape, space, layout

- Corners follow the mark: two opposite corners rounded, two nearly sharp. `--r-s` controls, `--r-m` figures, `--r-l` large surfaces. No pills, no uniform radius.
- No shadows and no cards as a default container. The exception is a screen standing on its table (`Tour`): what stands on something has a shadow, and nothing else does. Several things of a kind share one ruled lattice (`Found`, `PlanGrid`, `Safety`), not a row of boxes. Group with space, a change of ground, or a 1px `--line`.
- `<Container>` gives the 90rem page and the gutter. Sections use `--s-section`. Left aligned; let a visual run off the right edge rather than centring it.
- Breakpoints: 56rem (nav and hero), 60rem (two-column story), 75rem and 40rem tall (pinned story).

## Components

- `components/ui/Button.tsx`: `Button` (`solid`, `outline`, size `s`), `TextLink`. One solid button per view.
- `components/ui/Section.tsx`: `Section`, `Container`.
- `components/brand/Mark.tsx`: `Mark`, `Wordmark`, both `currentColor`.
- `components/story/Panels.tsx`: evidence, finding, draft and close panels. Reusable; set `--panel` for the font size.
- `components/home/Shared.module.css`: the section opening (one heading, one lead) and the note under a figure.
- `components/ui/CodeBlock.tsx`: code on graphite with a copy button. Comments are dimmed, nothing else is coloured.
- `components/ui/Tabs.tsx`: one ink line travels between tabs. `figure` is shared by every tab; `layout="beside"` sets the panel next to it, `layout="names"` sets the tabs as a column of large names.
- `components/diagram/Wire.tsx`: a right-angled wire placed in percent, so diagrams need no measuring. Used by the two below.
- `components/architecture`: the service and four journeys through it. `parts.ts` holds the parts, the wires and the words, with the Go files each was checked against. Change the code, then change this file.
- `components/integrations`: each provider's raw format, the records it becomes and what they meet in the ledger.
- `components/pt/proof`: the scene that opens the Portuguese home. See Motion.
- `components/pt/Tour.tsx`: photographs of the app in `public/telas`, one large screen for three steps, taken with the two files of the scene and without the browser's scrollbar. Take them again when those screens change; never redraw them by hand.
- `public/objeto`: the mark made of paper. See below.
- `components/motion`: `Enter`, the `MotionSwitch` (phone menu, footer; never in the bar) and the hero's `MotionPrompt`.
- `components/try`: the bench of `/try/`. Two sides, paper and graphite, ruled like a blank form until a file prints its first lines on them. The report below comes from `../reconciliation/report_template.html`: same tokens, same meaning for `--flag`, its own subset of Mona Sans.
- `components/pricing/TwoPaths.tsx`: self-hosted and commercial, shared by home and pricing.
- `lib/sample-day.ts`: the main sample data. Reuse it so the whole site tells one day.
- Links and routes come from `site.config.ts`.

### The documentation (`components/docs`)

Ruled like an open ledger: the index on the left, the page, and its margin with what is on it. All on `--black`, for reading.

- **What is sent is on graphite and what comes back is on white paper**, joined when one follows the other. It is the same pair as the bank and the sales, and it is the one bright thing on the page. In a guide, a fence marked `resposta` is the paper.
- Code is in one ink. What a person writes is white, names and punctuation step back. Nothing is yellow: an error there is an answer like any other.
- The open page is a sheet of paper on the index. A call that reads is an outline and one that writes is filled.
- The language chosen in one block is the language of every block of every page.
- The name of the group over the title says where the page is in the index. It is the one label above a heading on the site.

### The object

The opening and the end show the mark as a real thing: a statement folded over the list of sales. In the opening it is open and two lines are yellow. At the end it is closed and nothing is yellow. Those two pictures are the only decoration on the page, and the values printed on them are the ones in `lib/sample-proof.ts`.

They are rendered, not drawn. `scripts/object/sheets.html` prints the two papers (photograph `#a`, `#b`, `#a2`, `#b2` into `a.png`, `b.png`, `a2.png`, `b2.png`), and `scripts/object/scene.html` folds them with three.js and accumulates the light: `window.draw(takes.abertura)` returns a PNG. Serve the folder with the variable Mona Sans file as `mona.woff2` and `three` installed beside it, trim the result and save it as WebP at 1800 and 900 wide. Nothing of this ships with the site.

### Sample data

The seven lines are invented. Score 97, its signal points (60, 20, 14, 3), the six matches, the single high-severity finding and the totals were produced by running `tract reconcile` on them (default settings). The CLI report is in Portuguese; the English wording comes from the server's strings in `reconciliation/match.go` and `exceptions.go`. The adjustment and close were derived from `adjustment.go` and `close.go`, not from a run. `lib/sample-findings.ts` holds one line for each kind of finding and was checked the same way (that run also reports the unused candidate of the ambiguous pair as an orphan). `lib/chain.ts` hashes its entries at build time with the formula in `model/chain.go`. The five payloads in `components/integrations/providers.ts` are invented; each was run through its connector's own parser and the records through `tract reconcile` (payment matched with 95, fee `missing_in_ledger`, for all five). If you change a line, run it again. Always show the words "Illustrative data" or "Dados inventados" (or say so in the text) near it.

## The app (`console/`)

The same material, set for work: smaller, denser and ruled. Its tokens are in `console/src/styles/tokens.css`.

- **A black frame and one sheet.** The bar on top and the menu are on `--black` and stay. The work is on `--sheet`, round at two opposite corners, and on a wide screen it is the sheet that scrolls. Buying a plan uses the same frame. On a phone there is no frame: five screens at the thumb, the rest behind the menu button.
- **Four steps of dark, each with one job**: `--black` frame, `--sheet` work, `--panel` a framed part, `--carbon` what is selected or under the pointer. Separate with a 1px `--line`, never with a shadow. Only what floats over the page (the menus of the bar, the search box) has one.
- **Panels are allowed here**, unlike on the site: `Section` is a panel with a head. Lists reach both of its sides. Do not put a panel inside another. Forms use `split`, with the name and the reason beside the fields.
- **White paper is for the answer**: the bank's file, the sums, the bill. Nothing else on a screen is white except the main button and the emblem of the account.
- Every screen has an icon with the name of its address (`ui/Icon.jsx`, a grid of 20, line of 1.5). The menu, the head of the page, the empty state and the search box all read it from there. An icon never stands alone without its name, except in the folded menu, where the name is in the title.
- `--flag` keeps its one meaning. A count of open cases is yellow; a badge, a selected item or a button never is.
- The head of a page has one main button. What can be created from anywhere is under "Novo".

## Motion

**Travel, land, hold.** Things move along one axis at a time, arrive with a firm deceleration, then stay still. No bounce, no floating, no parallax, no endless loops. Every sequence ends.

- Durations: `--d-1` press, `--d-2` hover and exits, `--d-3` panels and menus, `--d-4` arrivals. Easings: `--e-land` for arrivals, `--e-travel` for moves between two places. GSAP equivalents are in `lib/motion.ts`; import GSAP only from there.
- A line arrives along its own row. A pair lands and gives slightly. A change of state wipes with `clip-path` from the edge it came from. Closing is the strap.
- **The Portuguese home has one authored moment, and the scroll performs it.** Two papers show the same total. They unroll, each line crosses to its pair, and three yellow lines are left whose sum explains why nobody saw them. Everything after it arrives once and stays quiet. `lib/sample-proof.ts` holds the lines; the sums have to stay equal, so run `tract reconcile` again after any change.
- On the English pages the hero and the story are the two authored moments. After the hero closes the day it makes one quiet pass over the seven rows (about 25 seconds, with the pause control on screen) and rests. From then on it only answers the pointer.
- **On the English pages every section arrives once.** The Portuguese sheet is mostly still: only statement strips and the answer of the assistant arrive. An arrival goes with the move that fits what it is: text is written along its row, statement strips come from the left and ledger strips from the right, lists travel in as lines, panels unfold downward, bars are drawn from their left end. The moves are named in `styles/enter.css`. Do not invent one per section, and never fade or rise a block.
- The two diagrams play a journey when they come into view and again only when the visitor asks. An unprompted run stays under five seconds.
- Hover wipes a fill or draws a line from the left edge. Buttons and plan cards also shift their rounded corner, like the fold of the mark. Nothing lifts, scales up or gains a shadow.

### Who decides whether the page moves

The system setting, until the visitor says otherwise. The switch stores `full` or `reduced` in `localStorage["tract-motion"]` and that wins. `lib/motion-script.ts` settles it in the head, before first paint, and writes `html[data-motion]`; `lib/motion-preference.ts` changes it later and keeps the reader's place on the page. `html[data-motion-ask]` shows the hero prompt, only while the system asks for less motion and nothing is stored.

### Rules for the code

- **Never use the `prefers-reduced-motion` media query in a component.** Read `html[data-motion="full"]` in CSS and `useMotion()` in React, or the switch will not reach it.
- Default CSS is the finished, static composition. Starting states live only under `html[data-motion="full"]`, so there is no flash, and no-JS and reduced motion get complete pages. If the bundle never loads, the head script falls back to the static page after six seconds.
- To make a block arrive, use `<Enter>` and put `data-move` on what moves inside it, with `style={order(i, delay)}` for the sequence.
- A GSAP hook takes `useMotion()` as a dependency with `revertOnUpdate: true`, and its cleanup restores the resting state.
- `@property` names are global to the site. Registered so far: `--wipe` and `--peek`. Do not reuse them for anything else.
- In the hero and the stage, GSAP animates unitless custom properties (`--x`, `--y`, `--z`, `--w`) and CSS turns them into transforms scaled by `--u`. Resizing needs no recalculation.
- Pinning is `position: sticky` in a tall track with a scrubbed timeline. No scroll hijacking, no GSAP pin.
- Anything that moves for more than five seconds has a pause control and stops off screen.
- The `PINNED` query in `useStory.ts` must match the one in `Story.module.css`.
