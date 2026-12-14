# capturing-journeys: Story-Driven, Maintainable UI Screenshots Powered by a Single Go CLI

[![CI](https://github.com/AcaiHi/capturing-journeys/actions/workflows/ci.yml/badge.svg)](https://github.com/AcaiHi/capturing-journeys/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AcaiHi/capturing-journeys)](https://github.com/AcaiHi/capturing-journeys/releases)
[![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)](src/go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

[繁體中文](README.md) | **English**

Finishing a frontend system is only half the work—capturing clean, consistent screenshots for manuals and walkthroughs is where the grind begins. Reaching a result screen requires logging in, seeding records, and filling out forms; re-shooting one screen weeks later leaves mismatched names and dates across chapters; editing a shared sidebar leaves you guessing which images went stale; and hardcoded callout coordinates break as soon as the layout shifts.

This repository ships both a **zero-dependency native Go single-binary CLI (`journey-ctl`)** and a **cross-platform Agent Skill**. It walks your app end-to-end along a `USER_STORY.md` through a minimal TypeScript/Playwright bridge so every shot has identical dimensions and coherent data, while `journey-ctl` validates `manifest.json`, tracks bidirectional source import dependencies, diffs screenshots, and renders smart-placed callout annotations—without requiring Python or Pillow.

**Contents**: [What It Does](#what-it-does) · [How It Works](#how-it-works-two-layer-architecture) · [Field Evolution & Benchmarks](#field-evolution--benchmarks) · [Common Scenarios](#common-scenarios) · [Prompting Tips](#prompting-tips) · [CLI Reference](#cli-reference) · [FAQ](#faq) · [Repository Layout](#repository-layout) · [Installation](#installation) · [Changelog](CHANGELOG.md)

---

## What It Does

| What you want | Just tell your Agent |
|---|---|
| Capture a finished frontend end-to-end | "The system is done—walk through our user story from start to finish and capture every screen" |
| Quick-capture a single new feature | "Capture normal, empty, and error states for the new search filter using quick-capture mode" |
| Find stale screenshots after a UI change | "I updated the sidebar and app title—which screenshots are now out of date?" |
| Re-shoot only affected chapters and inspect diffs | "Back up current PNGs, re-shoot Chapter 3, and rank visual diffs from largest to smallest" |
| Add non-overlapping callout boxes | "Annotate the Run Solver button and Violation Count on the solver result screenshot" |
| Handle non-deterministic screens (solver / LLM) | "These solver outputs change on every run—mark them volatile and guide review after re-shooting" |
| Capture animated or streaming interactions | "A static screenshot cannot show AI streaming—record a Playwright video and re-encode all keyframes" |
| Parallelize a large capture suite | "We have 80+ screens—split chapters across subagents and merge their manifest drafts" |

No commands to memorize. The agent proposes a structured screen table for your confirmation before shooting, then tracks every step with a visible checklist.

---

## How It Works (Two-Layer Architecture)

Responsibilities are strictly separated: **browser automation and DOM measurement stay in a minimal TypeScript/Playwright bridge (`_shoot.ts`, `_story.ts`, `_backend.ts`) inside the frontend project, while workspace installation, schema validation, import-graph hashing, pixel diffing, and annotation rendering run inside a single native Go binary (`journey-ctl`, ~3.77 MB, zero Python or Pillow dependencies).**

The architecture diagram below is compiled directly from declarative YAML using [AcaiHi/drawing-activity-flows](https://github.com/AcaiHi/drawing-activity-flows) (`actflow`):

![capturing-journeys Architecture and Maintenance Pipeline](docs/diagrams/architecture-en.png)

> Pure vector SVG and source definition: [architecture-en.svg](docs/diagrams/architecture-en.svg) · [architecture-en.yaml](docs/diagrams/architecture-en.yaml)

### Built-In Safeguards

- **Bidirectional Import-Graph Staleness Tracking**: Expands downward from each screen's source `entry` file (ignoring `import type` and `node_modules`) and upward to rendering shells (`App`, layouts, sidebars), excluding other screens' page entries so editing an unrelated page does not taint the entire suite.
- **Strict Manifest Schema Validation (`validate`)**: Rejects non-existent source `entry` paths (catching accidental route URLs like `/login` that would silently disable code tracking), invalid `kind`/`stability` enums, broken checkpoint prerequisites, and out-of-bounds annotation boxes.
- **Native Go Smart Annotation (`annotate`)**: Uses embedded `gofont/gobold` for identical typography across Windows, macOS, and Linux, adds outward `margin` so box borders never crush text, and scores 7 candidate badge positions by background grayscale standard deviation to pick the cleanest non-overlapping spot.
- **First-Class `volatile` Screen Handling**: Non-deterministic screens (solvers, live LLMs, async feeds) are declared upfront; stability reruns verify guard assertions without failing on expected pixel drift, and re-shoots always call them out for human visual review.
- **Cross-Platform Workspace Linking & Quick-Capture Mode**: `journey-ctl sync` uses admin-free Windows Directory Junctions (with `os.Lstat` broken-junction repair) and POSIX symlinks, supports `--target` for multi-agent setups, and absorbs single-feature quick capture from the legacy first-generation `capturing-screens` tool.

---

## Field Evolution & Benchmarks

`capturing-journeys` evolved out of real production use—starting from a first-generation per-feature screenshot tool (`capturing-screens`, 2026-09-24) and refined across multiple large frontend systems (including an 89-screen, 65-annotated-image production manual) up to `v2.0.0` (see [CHANGELOG.md](CHANGELOG.md) and [evals/eval-record.json](evals/eval-record.json)):

| Field Problem & Evolution | v1.0.0 (Python Baseline) | v2.0.0 (Go `journey-ctl`) | Verified By |
|---|---|---|---|
| URL `entry` silently broke staleness tracking | 89/89 screens had route URLs or `kind: static`; script silently stored `files: {}` with zero warnings | `validate` runs automatically in `record`/`check`, failing fast on missing source files or invalid enums | Issue #1 / PR #2 |
| Lost hover tooltips, clipped boxes, overlapping badges | `settle()` always cleared hover; no viewport bounds check; fixed top-left badges covered UI text | Backported `keepHover`, `writeMarks()`, viewport bounds guards, outward `margin`, and 7-slot grayscale avoidance | Issue #1 / PR #2 |
| Dual Python scripts, Pillow & OS font deps | Split `build.py` + `stale.py`, required Python 3.9+ and Pillow; broken Windows junction and POSIX symlink `check-ignore` edge cases | Single Go binary covering all 10 commands with embedded font, zero Python/Pillow deps, and cross-platform link checks | Issue #3 / PR #4 |
| Test coverage & image diff performance | 0 unit tests; boxed pixel diff took 17.75 ms and 2.04M allocs per 1280x800 frame | **78.7%** statement coverage across 5 packages (`-race` green); zero-alloc RGBA diff runs in **1.17 ms / 0 allocs** | Issue #5 / PR #6 |

### Go Micro-Benchmarks

Measured on Intel Core i7-14700F, Windows amd64, Go 1.24 (reproduce via `go test -run '^$' -bench . -benchmem ./internal/manifest ./internal/imaging` in `src/`):

| Benchmark | Workload | Time / Op | Memory & Allocations |
|---|---|---|---|
| `BenchmarkComparePNG1280` | Pixel-level RGB diff of two 1280x800 PNG frames (zero-alloc RGBA fast path) | **1.17 ms/op** | **0 B/op** (0 allocs/op) |
| `BenchmarkAnnotatePNG2560` | 2560x1600 (2x) PNG with 4 callout boxes, grayscale-stddev placement, and embedded font rendering | **22.16 ms/op** | 20.49 MB/op (64 allocs/op) |
| `BenchmarkComputeInputsGraph` | Full bidirectional import-graph closure + SHA-1 hashing across 20 pages, 20 components, and shared shell | **43.10 ms/op** | 1.72 MB/op (16,542 allocs/op) |
| Stripped binary size (`-ldflags "-s -w"`) | Windows amd64 standalone executable (with embedded font) | **3.77 MB** | — |

---

## Common Scenarios

### 1. Capturing a Completed Frontend End-to-End

> "Our app is ready—walk through the user story from login to solver output, capture every step, and annotate the key buttons."

The agent drafts `USER_STORY.md`, `facts.json`, and a manifest table for approval, validates source entries with `journey-ctl validate`, captures fixed-size PNGs, and runs 3x stability checks.

### 2. Targeted Re-Shoots After Refactoring

> "I changed the shared navigation bar and updated form copy—check which screenshots are stale, re-shoot only affected chapters, and rank the visual diffs."

`journey-ctl check` reports exact causes per chapter, `backup` snapshots old PNGs, and `compare` ranks visual differences so baselines are never overwritten blindly.

### 3. Single-Feature Quick Capture (Superseding Legacy `capturing-screens`)

> "I just built the export dialog—use quick-capture mode to shoot normal, unauthorized, and failure states."

Append a short story paragraph and feature spec, then validate and record into the same unified `manifest.json` and `inventory.md`.

---

## Prompting Tips

- **Provide persona, unit, and date upfront**: They live in `facts.json` so changing a name updates and flags every affected screen cleanly.
- **Call out dynamic screens early**: Solvers, live LLMs, and randomized feeds should be marked `volatile` at list time so 3x checks stay green.
- **Mention hover tooltips or mid-drag states**: The agent will enable `keepHover: true` or `writeMarks()` in `_shoot.ts`.
- **Skip downloading Playwright browsers**: Ask to use local Chrome (`channel: 'chrome'` in `playwright.config.ts`).

---

## CLI Reference

You can run `journey-ctl` directly from the terminal without an agent (assuming `journey-ctl` is installed on `PATH`):

```bash
# 1. Link skill and scaffold docs/ui-inventory/ (supports --target .gemini/skills)
journey-ctl sync --workspace .

# 2. Validate manifest schema, real entry paths, and prerequisites
journey-ctl validate

# 3. Record dependency hashes and marker boxes (--refresh-env refreshes all env hashes)
journey-ctl record

# 4. Staleness detection, backup, pixel diff, smart annotation, and housekeeping
journey-ctl check
journey-ctl backup
journey-ctl compare
journey-ctl annotate
journey-ctl inventory
journey-ctl dups
journey-ctl merge      # merge subagent _parts/*.manifest.json drafts
journey-ctl --version
```

---

## FAQ

**Q: Do I always need a full user story first?**
Full-system suites start from `USER_STORY.md` (the agent helps draft it if missing). For a single new feature, use the built-in quick-capture mode documented in `reference/story.md`.

**Q: Do I need Python or Pillow installed?**
No. Starting with `v2.0.0`, `journey-ctl` is a standalone native Go binary with an embedded bold font—your frontend workspace only needs Node.js and `@playwright/test`.

**Q: What happened to the earlier `capturing-screens` skill?**
`capturing-journeys` evolved directly from lessons learned running `capturing-screens` on real projects and now covers both full-story and single-feature workflows. See [CHANGELOG.md](CHANGELOG.md) for the full history.

**Q: Are screenshots identical across Windows and Linux?**
No—OS font rasterization differs. Capture a manual's final image set on one machine for visual consistency.

---

## Repository Layout

```text
capturing-journeys/
├── README.md / README.en.md          Bilingual documentation
├── CHANGELOG.md                      Full evolution history (v0.x screens -> v2.0.0 Go)
├── LICENSE                           MIT License
├── SKILL.md                          Installer skill entrypoint (journey-ctl sync)
├── docs/diagrams/                    Bilingual actflow architecture diagrams (YAML/SVG/PNG)
├── evals/                            Trigger & regression evaluation specs and records
├── src/                              Pure Go single-binary CLI source (journey-ctl)
│   ├── cmd/journey-ctl/main.go       CLI main package
│   └── internal/
│       ├── cli/                      Command dispatch and flag parsing
│       ├── syncer/                   Cross-platform junction/symlink & workspace scaffolder
│       ├── manifest/                 Schema validation & bidirectional import-graph hasher
│       ├── ops/                      record / check / merge / inventory / dups / backup
│       └── imaging/                  Zero-alloc PNG diff & grayscale-stddev smart annotator
└── payload/skill/                    The linked capturing-journeys skill body
    ├── SKILL.md                      Core capture and re-shoot workflow
    ├── reference/                    7 progressive-disclosure reference guides
    └── templates/                    Minimal TypeScript / Playwright bridge templates
```

---

## Installation

Requires **Node.js** (for `@playwright/test` in your frontend workspace) and the **`journey-ctl`** binary on `PATH` (download from Releases or install with Go 1.24).

1. **Clone into your skills directory**:

   ```bash
   git clone https://github.com/AcaiHi/capturing-journeys.git ~/.claude/skills/capturing-journeys-build
   ```

2. **Install `journey-ctl` onto `PATH`**: Download your platform binary from [GitHub Releases](https://github.com/AcaiHi/capturing-journeys/releases), rename it to `journey-ctl` (`journey-ctl.exe` on Windows), and place it in a directory on `PATH` (e.g., `~/.local/bin`, `/usr/local/bin`), or install from source into `$GOPATH/bin`:

   ```bash
   cd ~/.claude/skills/capturing-journeys-build/src
   go install -ldflags "-s -w" ./cmd/journey-ctl
   ```

3. **Sync into a frontend workspace** (run at the `package.json` root, or ask your agent to install `capturing-journeys`):

   ```bash
   journey-ctl sync --workspace . --payload ~/.claude/skills/capturing-journeys-build/payload/skill
   ```

   (If `journey-ctl` lives in `<repo>/bin/` on `PATH`, `--payload` is auto-detected.)

4. Review `baseURL`, `locale`, and `timezoneId` in `docs/ui-inventory/playwright.config.ts`, install `@playwright/test` if missing, and **start a new session** so the linked skill loads.
