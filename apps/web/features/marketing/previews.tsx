import { Check, Star, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";

// Static, theme-aware replicas of real product screens, built with the app's own components and
// fictional data. Crisp at any size and in dark mode; real screenshots can replace them later (plan PR 2).
// All of it is decorative: the surrounding copy carries the meaning, so screen readers skip it.

const candidates = [
  { name: "Rina Wijaya", email: "rina.w@example.com", pass: true, score: 92, mods: [100, 88], flags: 2, rating: 4 },
  { name: "Budi Santoso", email: "budi.s@example.com", pass: true, score: 84, mods: [90, 80], flags: 0, rating: 4 },
  { name: "Ayu Lestari", email: "ayu.l@example.com", pass: true, score: 78, mods: [80, 77], flags: 0, rating: 3 },
  { name: "Dimas Pratama", email: "dimas.p@example.com", pass: false, score: 61, mods: [70, 55], flags: 5, rating: null },
  { name: "Sari Kusuma", email: "sari.k@example.com", pass: false, score: 47, mods: [60, 38], flags: 1, rating: null },
] as const;

function Stars({ value }: { value: number | null }) {
  if (value === null) return <span className="text-muted-foreground">–</span>;
  return (
    <span className="inline-flex gap-0.5 text-amber-500">
      {Array.from({ length: 5 }, (_, i) => (
        <Star key={i} className={cn("size-3", i < value ? "fill-current" : "opacity-30")} />
      ))}
    </span>
  );
}

/** The M7 results table for a test. */
export function ResultsPreview({ rows = candidates.length }: { rows?: number }) {
  return (
    <div aria-hidden className="flex text-left text-sm">
      <div className="hidden w-44 shrink-0 flex-col gap-1 border-r p-3 lg:flex">
        <div className="mb-3 px-2">
          <div className="text-xs font-semibold">Assessment Platform</div>
          <div className="text-[11px] text-muted-foreground">Nusantara Labs</div>
        </div>
        {["Overview", "Library", "Tests"].map((l) => (
          <div
            key={l}
            className={cn("rounded-md px-2 py-1.5 text-xs text-muted-foreground", l === "Tests" && "bg-accent text-foreground")}
          >
            {l}
          </div>
        ))}
      </div>
      <div className="min-w-0 flex-1 p-4 md:p-6">
        <div className="flex flex-wrap items-center gap-2">
          <div className="text-base font-semibold md:text-lg">Backend Engineer – Go</div>
          <Badge variant="success">Open</Badge>
        </div>
        <div className="mt-1 text-xs text-muted-foreground">2 modules · 5 candidates finished · closes 20 Dec</div>
        <div className="mt-4 overflow-hidden rounded-lg border">
          <table className="w-full text-xs">
            <thead className="bg-muted/50 text-left text-muted-foreground">
              <tr>
                <th className="px-3 py-2 font-medium">Name</th>
                <th className="px-3 py-2 font-medium">Status</th>
                <th className="px-3 py-2 text-right font-medium">Score</th>
                <th className="hidden px-3 py-2 text-right font-medium sm:table-cell">Rate limiter</th>
                <th className="hidden px-3 py-2 text-right font-medium sm:table-cell">HTTP basics</th>
                <th className="px-3 py-2 text-right font-medium">Flags</th>
                <th className="hidden px-3 py-2 font-medium md:table-cell">Rating</th>
              </tr>
            </thead>
            <tbody>
              {candidates.slice(0, rows).map((c, i) => (
                <tr key={c.email} className={cn("border-t", i === 0 && "shadow-[inset_3px_0_0_var(--color-brand)]")}>
                  <td className="px-3 py-2">
                    <div className="font-medium">{c.name}</div>
                    <div className="hidden text-muted-foreground sm:block">{c.email}</div>
                  </td>
                  <td className="px-3 py-2">
                    <div className="flex gap-1">
                      <Badge variant="secondary" className="hidden sm:inline-flex">
                        Finished
                      </Badge>
                      <Badge variant={c.pass ? "success" : "destructive"}>{c.pass ? "Pass" : "Fail"}</Badge>
                    </div>
                  </td>
                  <td className="px-3 py-2 text-right font-medium tabular-nums">{c.score}%</td>
                  {c.mods.map((m, j) => (
                    <td
                      key={j}
                      className={cn("hidden px-3 py-2 text-right tabular-nums sm:table-cell", m < 60 && "text-destructive")}
                    >
                      {m}%
                    </td>
                  ))}
                  <td className={cn("px-3 py-2 text-right tabular-nums", c.flags > 0 && "text-amber-600")}>{c.flags}</td>
                  <td className="hidden px-3 py-2 md:table-cell">
                    <Stars value={c.rating} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

export const CASES = [
  { name: "Allows requests under the limit", ok: true },
  { name: "Blocks the request over the limit", ok: true },
  { name: "Window resets after 1s", ok: false },
  { name: "Separate limits per client", ok: true },
] as const;

/** One test case result row, as the attempt detail shows it. */
export function CaseRow({ name, ok, className }: { name: string; ok: boolean; className?: string }) {
  return (
    <div className={cn("flex items-center justify-between gap-3 rounded-md border bg-background px-3 py-2 text-xs", className)}>
      <span className="flex min-w-0 items-center gap-2">
        {ok ? (
          <Check className="size-3.5 shrink-0 text-success" />
        ) : (
          <X className="size-3.5 shrink-0 text-destructive" />
        )}
        <span className="truncate">{name}</span>
      </span>
      <Badge variant={ok ? "success" : "destructive"}>{ok ? "Passed" : "Wrong answer"}</Badge>
    </div>
  );
}

export const TIMELINE = [
  { at: "10:02:14", kind: "Left the tab", detail: "Question 2", tone: "amber" },
  { at: "10:02:41", kind: "Window lost focus", detail: "Question 2", tone: "muted" },
  { at: "10:09:05", kind: "Pasted text", detail: "Question 3 · 48 characters", tone: "amber" },
] as const;

/** The M8 integrity events list. */
export function TimelineList({ visible = TIMELINE.length }: { visible?: number }) {
  return (
    <ol className="relative grid gap-3 pl-5 text-xs before:absolute before:top-1 before:bottom-1 before:left-[5px] before:w-px before:bg-border">
      {TIMELINE.map((e, i) => (
        <li
          key={e.at}
          className={cn(
            "relative transition-[opacity,transform] duration-500",
            i < visible ? "opacity-100" : "translate-y-1 opacity-0",
          )}
        >
          <span
            className={cn(
              "absolute top-1 -left-5 size-[11px] rounded-full border-2 border-background",
              e.tone === "amber" ? "bg-amber-500" : "bg-muted-foreground/50",
            )}
          />
          <div className="flex flex-wrap items-baseline gap-x-2">
            <span className="font-mono text-muted-foreground tabular-nums">{e.at}</span>
            <span className="font-medium">{e.kind}</span>
          </div>
          <div className="text-muted-foreground">{e.detail}</div>
        </li>
      ))}
    </ol>
  );
}

/** The M7 attempt detail: code answer, per-case results, integrity events, rating. */
export function AttemptPreview() {
  return (
    <div aria-hidden className="grid gap-4 p-4 text-left text-sm md:grid-cols-[1.4fr_1fr] md:p-6">
      <div className="grid min-w-0 content-start gap-3">
        <div className="flex items-center justify-between gap-2">
          <div>
            <div className="font-semibold">Rina Wijaya</div>
            <div className="text-xs text-muted-foreground">Rate limiter · Go · submitted in 21m</div>
          </div>
          <div className="text-right">
            <div className="text-xl font-semibold tabular-nums">92%</div>
            <Badge variant="success">Pass</Badge>
          </div>
        </div>
        <pre className="overflow-hidden rounded-lg border bg-muted/40 p-3 font-mono text-[11px] leading-relaxed">
          <code>
            <span className="text-brand">func</span> (l *Limiter) Allow(id <span className="text-brand">string</span>){" "}
            <span className="text-brand">bool</span> {"{"}
            {"\n"}  l.mu.Lock(){"\n"}  <span className="text-brand">defer</span> l.mu.Unlock(){"\n"}  w := l.windows[id]
            {"\n"}  <span className="text-brand">if</span> time.Since(w.start) &gt; l.per {"{"}
            {"\n"}    w = window{"{"}start: time.Now(){"}"}
            {"\n"}  {"}"}
            {"\n"}  ...
          </code>
        </pre>
        <div className="grid gap-1.5">
          {CASES.map((c) => (
            <CaseRow key={c.name} {...c} />
          ))}
        </div>
      </div>
      <div className="grid content-start gap-4">
        <div className="rounded-lg border p-3">
          <div className="mb-3 text-xs font-medium">
            Integrity events <span className="text-muted-foreground">· 3</span>
          </div>
          <TimelineList />
        </div>
        <div className="rounded-lg border p-3">
          <div className="mb-2 text-xs font-medium">Review</div>
          <Stars value={4} />
          <div className="mt-2 rounded-md border bg-background p-2 text-xs text-muted-foreground">
            Clean, idiomatic Go. Missed the window reset edge case; worth a follow-up in the panel.
          </div>
        </div>
      </div>
    </div>
  );
}
