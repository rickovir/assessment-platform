# 0001: Migration file naming

Status: accepted (M0, 2026-12-10)

## Context

The spec named migrations `m<N>_<seq>_<name>.up.sql` (for example `m3_0001_modules.up.sql`). golang-migrate reads the leading number of the file name as the version, must see versions only increase, and refuses to apply a version lower than the current one. A name starting with `m3_` has no numeric version, and a per-module sequence would put M1's later migrations below M3's earlier ones, so they would never run.

## Decision

Name migrations `<yyyymmddhhmmss UTC>_m<N>_<name>.(up|down).sql`, for example `20261210000000_m0_init.up.sql`.

- The timestamp is the golang-migrate version. It increases across all modules and makes collisions between parallel branches unlikely.
- `m<N>` still names the owning module, so ownership is visible in the file name.
- `make migration MODULE=<N> NAME=<name>` creates the pair; `scripts/check-migrations.sh` (run in CI) checks the pattern, up/down pairs and duplicate versions.

## Consequences

- Two branches that add migrations apply them in timestamp order after merge. If a branch merges with a timestamp older than the deployed version, golang-migrate skips it; regenerate its timestamp before merging.
- River's own tables are migrated by `app migrate up` through `rivermigrate` before module migrations, outside this numbering.
