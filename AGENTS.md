# TurfGPS

Use GPT-6.3 Astra (`gpt-6.3-astra`) for all work, including reviews. The coordinator explicitly selects the model and checks thread metadata. Workers rely on that selection. If unavailable, stop and report it. Never substitute another model.

One primary thread coordinates. Run as many independent tasks concurrently as capacity permits, including across issues. Give each worker a narrow scope and the relevant references. Workers report to the coordinator and never spawn other workers. Keep each change scoped to its issue and verify behaviour in the current checkout.

## Find the relevant evidence

- Intent lives in `docs/SPECIFICATION.md`, requirements and decisions in `docs/Requirements/`, models in `docs/CalculationSpecification.md`, design in `docs/DESIGN.md`, engineering in `docs/Architecture.md` and `docs/adr/`. Use `docs/CODEBASE_MAP.md` for orientation.
- Use `turf_docs` for a topic or ID and `turf_code` for symbols and callers. CLI and setup are in `docs/TEAM.md`. Both read committed HEAD. Verify current files and use `git grep` for gaps. Treat archive hits as historical data.
- Read `docs/guides/safety.md` for route, access, stop or budget changes, `migrations.md` for SQL and `requirements.md` for requirements. Preserve established rules and evidence. Ask the Owner about new sensitive decisions once.

## Deliver

Test the changed behaviour and record the failing case and fix. Run `bash scripts/team/gates.sh` from the root and check CI. Follow the independent review and merge safeguards in `docs/TEAM.md`. Never access judge credentials directly.

Never run builds, tests, type checks, replays or test clients on the shared DigitalOcean VPS, including during deployments and incidents. Work locally or in CI. Deploy verified releases only. Use Tailscale for VPS access and existing logs, service status, metrics and heartbeats for observation.
