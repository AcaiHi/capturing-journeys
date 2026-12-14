# Changelog

All notable changes to `capturing-journeys` (and its first-generation predecessor `capturing-screens`) are documented in this file.

## [v2.0.1] - 2026-12-14

### Portable `PATH` Contract & Skill CI Hygiene — Issue #9

- Adopted `AcaiHi/skill-ci/.github/workflows/skill-hygiene.yml@v1` as a dedicated `hygiene` job in `.github/workflows/ci.yml`.
- Replaced machine-specific executable path boilerplate (hardcoded skill install directories and shell path variables) in `SKILL.md`, `payload/skill/SKILL.md`, `payload/skill/templates/agent-block.md`, `README.md`, and `README.en.md` with direct `PATH` invocations (`journey-ctl ...`) and standard `go install` / `PATH` installation instructions.
- Explicitly annotated legitimate default `--target .claude/skills` adapter lines in `src/internal/cli/cli.go` and `src/internal/syncer/syncer.go` with `skill-lint:allow:no-hardcoded-engine-dir`.

---

## [v2.0.0] - 2026-12-11

### Go Single-Binary Core Refactor (`journey-ctl`) — Issue #3 / PR #4, Issue #5 / PR #6, Issue #7 / PR #8

#### Motivation & Architectural Cut
Through production usage across multiple frontend applications, maintaining two separate Python scripts (`scripts/build.py` and `payload/skill/scripts/stale.py`) revealed recurring friction: users had to install Python 3.9+ and `Pillow` (`pip install pillow`) just to run image diffing and annotations, badge typography drifted across OS system fonts, broken Windows directory junctions were missed by `Path.exists()`, and POSIX symlinks broke `git check-ignore <link>/SKILL.md`.

In `v2.0.0`, the architecture is split cleanly at the true dependency boundary:
- **Pure Go Single Binary (`src/cmd/journey-ctl`)**: Consolidates all 10 commands (`sync`, `validate`, `record`, `check`, `merge`, `inventory`, `dups`, `backup`, `compare`, `annotate`) plus `--version` into a ~3.77 MB zero-runtime-dependency executable.
- **Minimal TypeScript / Playwright Bridge (retained)**: Keeps `payload/skill/templates/{playwright.config.ts,_shoot.ts,_story.ts,_backend.ts,state.spec.ts}` inside the frontend workspace where Node.js and `@playwright/test` naturally drive the browser and emit `screens/<id>.png` + `screens/<id>.meta.json`.

#### Added
- `internal/syncer`: Cross-platform workspace sync with Windows `os.Lstat` + `FILE_ATTRIBUTE_REPARSE_POINT` broken-junction detection, `--target` flag for multi-agent directories (`.claude/skills`, `.gemini/skills`, etc.), and POSIX-safe `git check-ignore` (fixing symlink traversal errors on Linux/macOS).
- `internal/manifest`: Strict schema validation (`validate`) and bidirectional import-graph closure with JSONC `tsconfig.json` / `jsconfig.json` path alias resolution.
- `internal/imaging`: Native Go PNG pixel diffing with a zero-allocation `*image.RGBA` / `*image.NRGBA` fast path (**1.17 ms/op, 0 B/op, 0 allocs/op** on 1280x800 frames, a 15x speedup over interface pixel reads) and native annotation rendering using embedded `gofont/gobold` + 7-slot grayscale standard deviation badge avoidance (**22.16 ms/op** on 2560x1600 2x PNGs).
- Full Go unit, integration, and race-detector test suites across all 5 internal packages (**78.7%** total statement coverage) plus reproducible Go micro-benchmarks.
- 4-platform GitHub Actions CI (`ubuntu-latest` + `windows-latest` + cross-compile) and tagged Release workflow (`windows/amd64`, `linux/amd64`, `darwin/amd64`, `darwin/arm64` + `checksums.txt`).
- Bilingual UML activity diagrams (`docs/diagrams/architecture-{zh,en}.{yaml,svg,png}`) compiled with `actflow v1.1.0` (`--strict-uml`, 0 errors / 0 warnings), symmetrical `README.md` / `README.en.md`, and updated `evals/eval-record.json`.

#### Removed
- Replaced `scripts/build.py`, `payload/skill/scripts/stale.py`, and Python regression tests with the Go implementation in `src/`.

---

## [v1.1.0] - 2026-12-11

### Field-Proven Bugfixes & Backports — Issue #1 / PR #2

Real-world execution on an 89-screen, 65-annotated-image production manual uncovered four critical silent failure modes fixed in this release:
- **Strict Manifest Validation**: Added `validate` subcommand and automatic schema/path checks in `record` and `check` to catch non-file `entry` values (such as route URLs `/login`) and invalid `kind` values (such as `static`), eliminating silent 100% empty `inputs.files` tracking failures.
- **Reliable Incremental Recording**: Updated `record` to recompute `inputs` whenever manifest `entry`/`needs` change (not only when `meta.json` mtime advances) and added `--refresh-env`.
- **`_shoot.ts` Real-World Backports**: Added `keepHover?: boolean` (for tooltip and hover popovers), `writeMarks()` (for mid-drag captures), `viewport` recording inside `<id>.meta.json`, and automatic viewport bounds checks for every marker locator.
- **Smart Annotation & Multiline Viewport Parsing**: Landed grayscale-stddev 7-candidate badge avoidance and outward `margin` expansion, calibrated default 2x readability (`width: 9`, `font: 36`, `margin: 4`), replaced fragile single-line `VIEWPORT` regex with `meta.json` viewport priority + multiline config fallback, and synchronized `reference/annotate.md`.
- **Single-Feature Quick-Capture Mode**: Documented a lightweight single-feature capture workflow in `reference/story.md` so users no longer need the legacy first-generation `capturing-screens` skill, and added optional deterministic Chromium rasterization flags in `playwright.config.ts`.
- Added MIT `LICENSE` and initial cross-platform CI.

---

## [v1.0.0] - 2026-10-11

### Initial Release of `capturing-journeys` (`d5601e4`, `3eca07f`)

Re-architected from the ground up based on field lessons from first-generation `capturing-screens`:
- Shifted from per-feature branch capture to story-driven end-to-end journeys (`USER_STORY.md`) with a single source of truth for on-screen facts (`facts.json`) and chapter checkpoints (`_story.ts`).
- Introduced `manifest.json` with `stable` vs. `volatile` (`solver`, `llm`, `time`, `async`, `scroll`), `chain` and `derivedFrom` propagation, and bidirectional import-graph staleness tracking (`stale.py`).
- Added page `textHash` checks and tightened `maxDiffPixels: 20` (replacing `maxDiffPixelRatio: 0.01` which missed small copy edits).
- Added dynamic element-bound callout annotations (`marks` + `annotate`), Playwright recording guidance (`reference/recording.md`), and parallel subagent capture with `_parts/*.manifest.json` merging (`merge`).
- Decoupled screenshot capture from downstream manual/video generation and standardized all skill documentation in Traditional Chinese with deterministic phrasing.

---

## [v0.1.0 - Predecessor] - 2026-09-24

### First-Generation `capturing-screens` (Historical Origin)

- Created the original workspace-linked screenshot installer (`capturing-screens-build`) using Windows Directory Junctions and Playwright fixed-size screenshots (`1280x800 x 2`) under `docs/ui-inventory/`.
- **Field Discovery (2026-09-29 ~ 2026-10-08)**: Deploying `capturing-screens` across two production frontend systems revealed that teams never invoked incremental `/capturing-screens add` during coding; instead, they captured complete journeys after implementation and independently invented storyboards, checkpoint data verifiers, element bounding-box recorders, and deterministic Chromium flags. Those real-world patterns directly shaped `capturing-journeys v1.0.0`.
