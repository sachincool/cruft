# cruft — ASCII gallery

Source-of-truth for the wordmark, hero block, mock TUI screenshots, and
dividers used in `README.md` and the CLI banner. Every block is
hand-aligned for monospace; copy-paste verbatim.

---

## 1. Wordmark (three variants)

### Variant 1 — modern half-block (recommended)

```text
█▀▀ █▀▀▄ █  █ █▀▀ ▀█▀   ░▒▓
█   █▀▀▄ █  █ █▀▀  █     ░▒▓
▀▀▀ ▀  ▀ ▀▀▀▀ ▀    ▀      ░▒
```

Three-row half-block letterforms with a stepped fade ramp on the right —
each row drops one shade, so the eye reads the letters being "eaten" from
the top-right corner. Tight 21-col body, 27 cols overall.

### Variant 2 — four-row solid (impact)

```text
█▀▀▀ █▀▀▄ █   █ █▀▀▀ ▀▀█▀▀  ▓
█    █▀▀▄ █   █ █▀▀    █    ▓▒
█    █  █ █   █ █      █    ▓▒░
▀▀▀▀ ▀  ▀  ▀▀▀  ▀      ▀    ▒░
```

Heavier four-row build. Fade is a triangular wedge that grows downward,
so the bottom right is most eaten. Reads as a banner — use this for the
CLI `--version` splash and the top of the README, not in body copy.

### Variant 3 — experimental notched-T

```text
█▀▀▖ █▀▀▄ █  █ █▀▀ ▀█▀   ▓▒░
█    █▀▀▄ █  █ █▀▀  █     ▒░
▀▀▀▘ ▀  ▀ ▀▀▀▀ ▀    ▀      ░
```

Same skeleton as Variant 1 but with quadrant corners (`▖▘`) carved into
the C, treating the whole wordmark as one cut shape rather than five
discrete glyphs. More opinionated — argue for it if cruft is doubling
down on a brutalist mark; argue against if Variant 1 has to survive on
every terminal font.

---

## 2. README hero block

```text
┌──────────────────────────────────────────┐   █▀▀ █▀▀▄ █  █ █▀▀ ▀█▀  ░▒▓
│ before   ██████████████████████   47 GB  │   █   █▀▀▄ █  █ █▀▀  █    ░▒
│  after   █████▓▒░░░░░░░░░░░░░░░   12 GB  │   ▀▀▀ ▀  ▀ ▀▀▀▀ ▀    ▀     ░
└──────────────────────────────────────────┘   decruft your dev laptop.
                  −35 GB freed                 one binary · 56 cleaners · macOS
```

Width: 79 cols. Height: 5 rows. The before/after bar is the visual hook —
the "after" row literally uses the brand fade (`█▓▒░`) to show what got
eaten. The `−35 GB freed` sits centered under the box, accent-green in
the rendered README.

---

## 3. Mock TUI screenshots

### 3a. `cruft doctor`

```text
$ cruft doctor
  cargo                  ready
  gradle                 in use (java)
  maven                  risky · re-downloads every Maven dep on next build (slow on poor networks)
  npm                    in use (node)
  pip                    ready
  trash                  risky · deleted files are gone for good unless you use --safe
  xcode-derived          ready

49 more not installed here.
```

### 3b. TUI select screen

```text
  C R U F T ░▒▓

What to clean

LANGUAGE PACKAGE CACHES
▶ [✓] cargo                  2.7 GB
  [✓] pip                    612 MB
  [ ] maven                  430 MB  risky

SYSTEM & APPS
  [✓] xcode-derived          3.9 GB

PROJECT BUILD ARTIFACTS
  [✓] project-artifacts      1.2 GB  3 folders, tab to list

Skipped, in use: npm, gradle

────────────────────────────────────────────────────────────────────────────────
Selected 8.4 GB · deletes for good
space pick · enter clean · ? help · q quit
```

### 3c. Summary after a real run

```text
  ✓ cargo                  2.7 GB
  ✓ pip                    612 MB
  ✓ xcode-derived          3.9 GB
  ✓ project-artifacts      1.2 GB

Deleted 8.4 GB. Free space: 20 GB → 28.4 GB
Risky, not cleaned: maven (430 MB). Add `--include-risky` to clean them.
Skipped, in use: npm (node), gradle (java)
```

---

## 4. Section dividers

### Variant 1 — minimal

```text
────────────────────────────────────────────────────────────────────────────────
```

A single horizontal rule, full 80 cols. Use between body sections where
the heading already carries the weight.

### Variant 2 — brand fade

```text
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━ ░▒▓
```

Heavy rule with the brand fade tucked at the right edge. Use once per
page — typically right under the hero block — to echo the wordmark.

### Variant 3 — shaded ramp

```text
░░░░░▒▒▒▒▒▓▓▓▓▓██████████████████████████████████████▓▓▓▓▓▒▒▒▒▒░░░░░
```

A symmetric ramp that builds to solid and fades back. Use as a section
break between major chapters (Install / Use / Safety / Develop) when you
want a visible page-turn.
