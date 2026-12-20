---
name: codebase-map
description: Load before TurfGPS recon to locate code, architecture and behaviour.
---

# Codebase Map — Start Here for Recon

## Which map is authoritative — check the tree, do not assume

Always recon before coding. Check the tree every time and verify the ticket's specific behaviour against it. Use the first match below and read only relevant or required sections of each document.

```bash
ls docs/CODEBASE_MAP.md service/go.mod web/package.json 2>/dev/null
```

1. If `docs/CODEBASE_MAP.md` exists, start with the relevant directory or package there, then consult the corresponding sections of `Architecture.md`.
2. A `service/` or `web/` manifest without a map means code exists. Use the tree and `Architecture.md`. Report the missing map as a docs defect (*When code arrives*).
3. With neither, use `docs/Architecture.md` as the map.

Skip the deleted Next.js prototype even for orientation. Port nothing from it. Its MongoDB index reversed coordinates.

Use `Architecture.md § Runtime topology` for component interactions, `Architecture.md § Ports and adapters` for interfaces and first implementations, and `Architecture.md § Technology decisions` for choices, reasons and costs. Decisions bind until revised.

For behaviour use `SPECIFICATION.md`, calculations `CalculationSpecification.md`, UI `DESIGN.md`. For gaps or open questions, consult the relevant closing section.

## Orientation rules

- The pipeline consumes provider interfaces only, never concrete adapters. Add a country's dataset by implementing and registering an adapter. Leave the optimizer unchanged.
- D1 keeps corridor buffers, proximity filters and activity-baseline nearest-neighbour queries in PostGIS SQL, never in Go.
- Retain solve sessions in the stateful service. Serverless and recomputation violate `Architecture.md § Response time and progressive results`.
- Use the same Valhalla tiles for car and pedestrian routing so both halves of a stop agree.

## When code arrives

Create the maintained directory map `docs/CODEBASE_MAP.md` with the first structural work. Update it in every PR that changes structure, including new packages or moved responsibilities. Report drift from disk as a docs defect warranting `needs-re`.
