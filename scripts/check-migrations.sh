#!/usr/bin/env bash
# Checks the migration files in $1:
#   - names are <14-digit UTC timestamp>_m<0-8>_<snake_case>.(up|down).sql
#   - every up has a down, and every down has an up
#   - no two migrations share a version
set -euo pipefail
dir="${1:?usage: check-migrations.sh <dir>}"
pattern='^[0-9]{14}_m[0-8]_[a-z0-9_]+\.(up|down)\.sql$'
fail=0
seen=" "

for f in "$dir"/*.sql; do
  [ -e "$f" ] || continue
  name=$(basename "$f")
  if ! [[ $name =~ $pattern ]]; then
    echo "bad migration name: $name (want <yyyymmddhhmmss>_m<N>_<name>.up.sql)"
    fail=1
    continue
  fi
  version=${name%%_*}
  if [[ $name == *.up.sql ]]; then
    stem=${name%.up.sql}
    if [ ! -f "$dir/$stem.down.sql" ]; then
      echo "missing down migration for $name"
      fail=1
    fi
    if [[ $seen == *" $version "* ]]; then
      echo "duplicate version $version ($name)"
      fail=1
    fi
    seen="$seen$version "
  else
    stem=${name%.down.sql}
    if [ ! -f "$dir/$stem.up.sql" ]; then
      echo "down migration without up: $name"
      fail=1
    fi
  fi
done

if [ "$fail" -eq 0 ]; then
  echo "migrations ok"
fi
exit "$fail"
