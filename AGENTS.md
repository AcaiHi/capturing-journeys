# AGENTS.md — capturing-journeys

## Mission & Scope
- Single responsibility: install and repair the `capturing-journeys` skill link and `docs/ui-inventory/` scaffold via `journey-ctl`.
- Core deliverables: `journey-ctl` Go CLI (`src/`), `SKILL.md` (`capturing-journeys-build`), `payload/skill/`, bilingual docs, and `actflow` diagrams.
- Source of truth: modify link/scaffold logic in `src/` and skill payload in `payload/skill/`; keep `evals/eval-record.json` current.

## Non-Goals (Out of Scope)
- Do not capture or run Playwright UI screenshots directly inside `journey-ctl` (installer scope only; capture runs via `payload/skill/`).
- Do not overwrite user-authored test states or text outside `<!-- capturing-journeys:begin/end -->` markers.
- Keep detailed UI journey capture rules inside `payload/skill/` rather than expanding the root installer `SKILL.md`.

## Engineering & Hygiene Red Lines
- Run `go vet ./...` and `go test -race -count=1 ./...` in `src/` before pushing.
- Run `skill-lint check . --profile oss-skill --git-log --strict` (zero Emoji, zero PII, zero `Co-Authored-By`).
- Never push binaries or machine-local paths; keep `SKILL.md` concise and `PATH`-based.
