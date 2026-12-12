import { Check, Mail } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { STEPS } from "./content";
import { CaseRow } from "./previews";
import { Reveal } from "./reveal";
import { Section } from "./section";

// A small product fragment per step (Clerk-style crops), decorative.
const fragments = [
  <div key="verify" className="grid gap-1.5">
    <CaseRow name="Sample input" ok />
    <div className="flex items-center gap-2 text-[11px] text-success">
      <Check className="size-3" /> Verify passed on 4 of 4 cases
    </div>
  </div>,
  <div key="test" className="grid gap-1.5 text-xs">
    {[
      ["1", "Rate limiter", "45 min"],
      ["2", "HTTP basics", "15 min"],
    ].map(([n, name, t]) => (
      <div key={n} className="flex items-center gap-2 rounded-md border bg-background px-2.5 py-1.5">
        <span className="grid size-4 place-items-center rounded bg-muted text-[10px]">{n}</span>
        <span className="flex-1 truncate">{name}</span>
        <span className="font-mono text-muted-foreground">{t}</span>
      </div>
    ))}
  </div>,
  <div key="mail" className="rounded-md border bg-background p-2.5 text-xs">
    <div className="flex items-center gap-2 font-medium">
      <Mail className="size-3.5 text-brand" /> Your test: Backend Engineer – Go
    </div>
    <div className="mt-1.5 h-1.5 w-4/5 rounded bg-muted" />
    <div className="mt-1 h-1.5 w-3/5 rounded bg-muted" />
    <div className="mt-2 inline-block rounded bg-foreground px-2 py-0.5 text-[10px] text-background">Start the test</div>
  </div>,
  <div key="results" className="grid gap-1.5 text-xs">
    {[
      ["Rina W.", "92%", true],
      ["Dimas P.", "61%", false],
    ].map(([n, s, ok]) => (
      <div key={n as string} className="flex items-center gap-2 rounded-md border bg-background px-2.5 py-1.5">
        <span className="flex-1 truncate">{n}</span>
        <span className="font-medium tabular-nums">{s}</span>
        <Badge variant={ok ? "success" : "destructive"}>{ok ? "Pass" : "Fail"}</Badge>
      </div>
    ))}
  </div>,
];

export function Steps() {
  return (
    <Section id="how-it-works" eyebrow="How it works" title="From question to shortlist in four steps.">
      <ol className="relative grid gap-10 md:grid-cols-4 md:gap-6">
        {/* The connecting line: left edge on mobile, across the top on desktop. */}
        <div aria-hidden className="absolute top-0 bottom-0 left-4 w-px bg-border md:top-4 md:right-0 md:bottom-auto md:left-4 md:h-px md:w-auto" />
        {STEPS.map((s, i) => (
          <li key={s.title} className="relative pl-12 md:pl-0">
            <Reveal delay={i * 80}>
              <span className="absolute top-0 left-0 grid size-8 place-items-center rounded-full border bg-background font-mono text-sm font-semibold text-brand shadow-sm md:relative">
                {i + 1}
              </span>
              <h3 className="mt-0 text-lg font-semibold md:mt-5">{s.title}</h3>
              <p className="mt-2 text-sm text-pretty text-muted-foreground">{s.body}</p>
              <div aria-hidden className="mt-5 rounded-lg border bg-muted/40 p-3">
                {fragments[i]}
              </div>
            </Reveal>
          </li>
        ))}
      </ol>
    </Section>
  );
}
