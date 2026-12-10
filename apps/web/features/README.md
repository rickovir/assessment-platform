# features/

One folder per module, holding its client components, hooks and Zod schemas:
`library/` (M3), `tests/` (M4), `runner/` (M5), `results/` (M7).
Routes in `app/` stay thin and import from here. `system/` is M0's.
