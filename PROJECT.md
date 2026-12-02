# Project: TraumaTeam Polyglot HEMS Dispatch Engine, Packaging, and Delivery

## Architecture
TraumaTeam is a safety-critical Helicopter Emergency Medical Services (HEMS) mission feasibility and dispatch decision engine under FAA 14 CFR Part 135 Subpart L (§§ 135.609, 135.611, 135.615) and 14 CFR § 135.267 (Crew Duty Limits).
- **Physics Core**: Rust (`crates/traumateam_rfm`) compiling to `cdylib` and `rlib` with OEM RFM tables for **Airbus H145 (BK117 D-2)**, **Bell 429 GlobalRanger**, and **Airbus EC135 P2+ (PW206B2)**.
- **Weather & Telemetry Gateway**: Go (`services/weather_ingest`) with gRPC `:50051`, HTTP/WebSocket `:8080`, CGO FFI to Rust on Linux/macOS (`ffi.go`), and native `syscall.LazyDLL` loading on Windows (`ffi_nocgo_windows.go`).
- **Reference & Verification Engine**: Python (`traumateam/`, `tests/`) with NumPy, SciPy, Pydantic, Hypothesis, and 6-scenario benchmark runner (`demo_dispatch.py`).
- **Dispatcher HUD UI**: Svelte 5 / TypeScript (`frontend/`, including `ForeFlightIntakeStrip.svelte` and `PresetCodeModal.svelte`) and standalone zero-dependency console (`traumateam_console.html`).
- **Containerization**: Multi-stage `Dockerfile` and `docker-compose.yml`.

## Feature Inventory
| # | Feature | Description | Milestone | Source |
|---|---------|-------------|-----------|--------|
| 1 | Dead Code & Artifact Cleanup | Remove legacy/redundant `services/weather_ingest/pkg/websocket`, duplicate main in `cmd/server`, root egg-info, clean temporary artifacts | M1 | Survey |
| 2 | Packaging & CLI Scripts | Modernize `pyproject.toml` with `[project.scripts]` (`traumateam = "traumateam.cli:main"`, `traumateam-demo = "demo_dispatch:main"`), `traumateam/__main__.py`, and typing marker `py.typed`; support H145, Bell 429, and EC135 P2+ plus `--elapsed-duty`/`--max-duty` | M2 | Survey |
| 3 | Root Multi-Stack Makefile | Top-level `Makefile` with targets (`all`, `build`, `test`, `demo`, `lint`, `clean`, `docker-up`) unifying the 4 language stacks | M2 | Survey |
| 4 | Rich Multi-Scenario Demo Runner | Upgrade `demo_dispatch.py` to a 6-scenario benchmark suite (Nominal Lowland GO, High DA OGE Deficit, Severe Convective SIGMET, Jet-Streak Fuel Exhaustion, Bell 429 Lateral CG Asymmetry, EC135 P2+ Multi-Leg & FAR 135.267 Duty Clock) with formatted dispatch release tables | M3 | Survey |
| 5 | Repository Governance & Proprietary License | Maintain `LICENSE` (Proprietary — All Rights Reserved), `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md` | M4 | Survey |
| 6 | GitHub Issue & PR Templates | Maintain `.github/ISSUE_TEMPLATE/bug_report.md`, `feature_request.md`, and `.github/pull_request_template.md` | M4 | Survey |
| 7 | GitHub Actions CI/CD Pipeline | Maintain `.github/workflows/ci.yml` matrix pipeline running automated tests across Rust, Go, Python (via `uv`), and Frontend, plus GitHub Pages deployment (`pages.yml`) | M4 | Survey |
| 8 | Polished README & Standalone Console | Maintain `README.md` with status badges, quickstart guides, and cross-platform instructions; ship zero-dependency offline `traumateam_console.html` | M4 | Survey |
| 9 | EC135 P2+ Multi-Leg & FAR 135.267 Engine | Certified Airbus EC135 P2+ (PW206B2) RFM engine, 14 CFR § 135.267 14-hour crew duty clock, `ForeFlightIntakeStrip.svelte`, `PresetCodeModal.svelte`, and Real Test Case default boot preset | M5 | Engineering |

## Milestones
| # | Name | Scope | Dependencies | Status |
|---|------|-------|-------------|--------|
| 1 | Cleanup & Code Optimization | Clean obsolete packages, duplicate main entries, and transient build artifacts | none | DONE |
| 2 | Packaging & Build Automation | `pyproject.toml` CLI entry points, `__main__.py`, `py.typed`, root `Makefile` | M1 | DONE |
| 3 | Demo Polish & Verification | 6-scenario aviation benchmark dispatch runner, verify standalone console | M2 | DONE |
| 4 | GitHub Infrastructure & Docs | GitHub CI matrix workflow, proprietary license, governance files, issue/PR templates, README | M3 | DONE |
| 5 | EC135 P2+ & Operational Hardening | EC135 P2+ RFM engine, FAR 135.267 duty clock, Windows DLL FFI, WS autoReconnect & Origin allowlist | M4 | DONE |

## Interface Contracts
### CLI & Entry Points
- `uv run traumateam --help` or `python -m traumateam`: Python package CLI entry point (`dispatch`, `airframe`, `regulations` supporting `H145`, `BELL429`, `EC135P2+`).
- `uv run python demo_dispatch.py` or `uv run traumateam-demo`: 6-scenario dispatch benchmark.
- Root `make test`: Executes all 4 test suites (Rust, Go, Python, Svelte).
- Root `make demo`: Executes CLI demo runner.
