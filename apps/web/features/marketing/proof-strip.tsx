import { FACTS, LANGUAGES } from "./content";
import { Reveal } from "./reveal";

export function ProofStrip() {
  return (
    <section aria-label="At a glance" className="border-y bg-muted/30">
      <div className="mx-auto grid max-w-6xl gap-10 px-6 py-12 md:grid-cols-[auto_1fr] md:items-center md:gap-16">
        <div className="flex flex-wrap items-center gap-2">
          <span className="mr-1 text-sm text-muted-foreground">Graded in</span>
          {LANGUAGES.map((l) => (
            <span key={l} className="rounded-full border bg-background px-3 py-1 font-mono text-xs">
              {l}
            </span>
          ))}
        </div>
        <dl className="grid gap-8 sm:grid-cols-3">
          {FACTS.map((f, i) => (
            <Reveal key={f.label} delay={i * 60}>
              <dt className="sr-only">{f.label}</dt>
              <dd>
                <div className="text-3xl font-semibold tracking-tight">{f.value}</div>
                <div className="mt-1 text-sm text-muted-foreground">{f.label}</div>
              </dd>
            </Reveal>
          ))}
        </dl>
      </div>
    </section>
  );
}
