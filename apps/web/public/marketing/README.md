# Landing page assets

Images for the public landing page (`features/marketing`). See DESIGN.md §4.4 and
docs/landing-page-implementation-plan.md (PR 2).

## `shots/`: product screenshots

Real screens captured at 2× by `e2e/marketing-shots.spec.ts`. The spec seeds a fictional company,
"Nusantara Labs", through the public API: a quiz and a Go module, a "Backend Engineer – Go" test, and six
candidates with varied scores, integrity events and reviews. It then signs in and captures:

| File | Screen |
|---|---|
| `results-light.png` | Test → Results table |
| `test-overview-light.png` | Test overview |
| `attempt-light.png` | Candidate attempt detail |
| `timeline-light.png` | Integrity events panel |
| `scores-light.png` | Scores panel of the attempt |
| `module-verify-light.png` | Programming question editor after Verify passed |

Run it with Postgres up (`make up`), from `apps/web`, with no other `next dev` running in this folder:

```sh
SHOTS=1 E2E_COMPANY="Nusantara Labs" E2E_EMAIL=hiring@nusantara-labs.example \
E2E_PASSWORD=demo-password-not-secret E2E_API_PORT=8194 E2E_WEB_PORT=3194 \
DATABASE_URL="postgres://app:app@localhost:5432/app_tutorial_e2e?sslmode=disable" \
corepack pnpm exec playwright test --project shots
```

Each run adds a new copy of the test to that company, which is harmless. The fake code runner passes every
case, so scores vary through the quiz; point `JUDGE0_URL` at a real Judge0 in `e2e/backend.sh` if you want
failing cases. Only light screenshots exist: the dashboard has no dark mode yet (plan D9).

The page currently draws its product views as HTML replicas (`features/marketing/previews.tsx`), which stay
sharp and follow dark mode. Use these screenshots where a real capture is better, for example the Open Graph
image, decks and docs, and re-run the spec when the dashboard UI changes.

## `photos/`: Unsplash photos

`SHORTLIST.md` lists the candidates per slot. Chosen files go here as `{slot}.jpg` (hero 2400×1350,
candidate 1200×1500, cta 2400×1030), each credited in `CREDITS.md`. Budget: hero ≤ 180 KB, others
≤ 120 KB at the largest served size.
