# Tract website design system

Binding rules on content are in `BRIEF.md`. This file covers how things look and move.

## Idea

The mark is two bands folded toward each other. The site treats them as the two sides of a reconciliation: **paper is the statement, graphite is the ledger, silver is what binds them.** Every visual is built from lines of a statement, not from icons or abstract shapes. Spend new ideas on that material before inventing another.

## Colour (`styles/tokens.css`)

- `--black` ground, `--paper` statement and text on black, `--carbon` ledger, `--mist` light ground, `--silver` / `--steel` metal, `--slate` secondary text on light.
- `--flag` marks a line that does not reconcile (or an entry that fails verification), and nothing else. Never a button, link, icon, highlight or decoration. Text on it is black.
- Silver gradients belong to the strap (the closed state) only.
- Set `data-ground="black | mist | paper"` on a section (`<Section ground>` does it). Inside, use the roles: `--ink`, `--ink-2`, `--line`, `--action`. Do not hardcode greys.
- Alternate grounds so neighbouring sections differ. Home runs black, paper, mist, black, mist, paper, black, mist, black. `data-ground="carbon"` is for code and figures inside a section, never for a section.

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
- No shadows and no cards as a default container. Group with space, a change of ground, or a 1px `--line`.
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
- `components/motion`: `Enter`, the `MotionSwitch` (bar, phone menu, footer) and the hero's `MotionPrompt`.
- `components/try`: the bench of `/try/`. Two sides, paper and graphite, ruled like a blank form until a file prints its first lines on them. The report below comes from `../reconciliation/report_template.html`: same tokens, same meaning for `--flag`, its own subset of Mona Sans.
- `components/pricing/TwoPaths.tsx`: self-hosted and commercial, shared by home and pricing.
- `lib/sample-day.ts`: the main sample data. Reuse it so the whole site tells one day.
- Links and routes come from `site.config.ts`.

### Sample data

The seven lines are invented. Score 97, its signal points (60, 20, 14, 3), the six matches, the single high-severity finding and the totals were produced by running `tract reconcile` on them (default settings). The CLI report is in Portuguese; the English wording comes from the server's strings in `reconciliation/match.go` and `exceptions.go`. The adjustment and close were derived from `adjustment.go` and `close.go`, not from a run. `lib/sample-findings.ts` holds one line for each kind of finding and was checked the same way (that run also reports the unused candidate of the ambiguous pair as an orphan). `lib/chain.ts` hashes its entries at build time with the formula in `model/chain.go`. The five payloads in `components/integrations/providers.ts` are invented; each was run through its connector's own parser and the records through `tract reconcile` (payment matched with 95, fee `missing_in_ledger`, for all five). If you change a line, run it again. Always show the words "Illustrative data" (or say so in the text) near it.

## Motion

**Travel, land, hold.** Things move along one axis at a time, arrive with a firm deceleration, then stay still. No bounce, no floating, no parallax, no endless loops. Every sequence ends.

- Durations: `--d-1` press, `--d-2` hover and exits, `--d-3` panels and menus, `--d-4` arrivals. Easings: `--e-land` for arrivals, `--e-travel` for moves between two places. GSAP equivalents are in `lib/motion.ts`; import GSAP only from there.
- A line arrives along its own row. A pair lands and gives slightly. A change of state wipes with `clip-path` from the edge it came from. Closing is the strap.
- The hero and the story are the two authored moments. After the hero closes the day it makes one quiet pass over the seven rows (about 25 seconds, with the pause control on screen) and rests. From then on it only answers the pointer.
- **Every section arrives once**, with the move that fits what it is: text is written along its row, statement strips come from the left and ledger strips from the right, lists travel in as lines, panels unfold downward, bars are drawn from their left end. The moves are named in `styles/enter.css`. Do not invent one per section, and never fade or rise a block.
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
