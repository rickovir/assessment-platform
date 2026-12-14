#!/usr/bin/env bash
# Starts the Go API and worker for the Playwright tests (playwright.config.ts
# runs it). Needs Postgres at DATABASE_URL (`make up` locally, a service in
# CI). The worker uses the fake code runner (JUDGE0_URL=fake): every case
# passes, so no Judge0 is needed.
set -euo pipefail
cd "$(dirname "$0")/../../api"

export APP_ENV=test
export JUDGE0_URL=fake
export HTTP_ADDR="${E2E_API_ADDR:-:8181}"
export WEB_BASE_URL="${E2E_WEB_URL:-http://localhost:3100}"
export LOG_LEVEL="${LOG_LEVEL:-warn}"

go build -o bin/e2e-app ./cmd/app
./bin/e2e-app migrate up
# The recruiter the tests sign in as; a second run finds it already there.
# E2E_COMPANY names the company (the marketing screenshots use a fictional one).
SEED_PASSWORD="$E2E_PASSWORD" ./bin/e2e-app seed company --name "${E2E_COMPANY:-E2E Company}" --admin-email "$E2E_EMAIL" >/dev/null 2>&1 || true

./bin/e2e-app worker &
worker=$!
trap 'kill "$worker" 2>/dev/null || true' EXIT INT TERM
./bin/e2e-app serve
