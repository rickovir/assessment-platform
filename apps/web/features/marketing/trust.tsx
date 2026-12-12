import { Ban, Eye } from "lucide-react";
import { INTEGRITY_ASSURANCE, INTEGRITY_RECORDED } from "@/features/integrity/notice";
import { PHOTOS, TRUST } from "./content";
import { Photo } from "./photo";
import { Reveal } from "./reveal";
import { Section } from "./section";
import { TimelineDraw } from "./timeline-draw";

export function Trust() {
  return (
    <Section id="candidates" eyebrow={TRUST.eyebrow} title={TRUST.title} lead={TRUST.lead} align="left">
      <div className="grid gap-10 lg:grid-cols-[0.9fr_1.1fr] lg:items-center">
        {/* Portrait photo with the live timeline floating on it. */}
        <Reveal className="relative mx-auto w-full max-w-md lg:max-w-none">
          <div className="relative aspect-[4/5] overflow-hidden rounded-2xl border">
            <Photo photo={PHOTOS.candidate} sizes="(min-width: 1024px) 480px, 90vw" />
            <div className="absolute inset-0 bg-gradient-to-t from-black/40 to-transparent" />
          </div>
          <div className="absolute right-4 bottom-4 left-4 rounded-xl bg-background/75 p-4 shadow-xl ring-1 ring-border backdrop-blur-md sm:right-auto sm:-bottom-6 sm:-left-6 sm:w-72">
            <div className="mb-3 text-xs font-medium">
              Integrity events <span className="text-muted-foreground">· shown to the recruiter</span>
            </div>
            <TimelineDraw />
          </div>
        </Reveal>

        <div className="grid gap-6">
          <div className="grid gap-6 sm:grid-cols-2">
            <Reveal className="rounded-xl border bg-card p-5">
              <h3 className="flex items-center gap-2 font-semibold">
                <Eye aria-hidden className="size-4 text-muted-foreground" /> What we record
              </h3>
              <ul className="mt-4 grid gap-3 text-sm text-muted-foreground">
                {INTEGRITY_RECORDED.map((item) => (
                  <li key={item} className="flex gap-2">
                    <span aria-hidden className="mt-2 size-1.5 shrink-0 rounded-full bg-muted-foreground/60" />
                    {item}
                  </li>
                ))}
              </ul>
            </Reveal>
            <Reveal delay={80} className="rounded-xl border bg-card p-5">
              <h3 className="flex items-center gap-2 font-semibold">
                <Ban aria-hidden className="size-4 text-muted-foreground" /> What we never do
              </h3>
              <ul className="mt-4 grid gap-3 text-sm text-muted-foreground">
                {TRUST.never.map((item) => (
                  <li key={item} className="flex gap-2">
                    <span aria-hidden className="mt-2 size-1.5 shrink-0 rounded-full bg-muted-foreground/60" />
                    {item}
                  </li>
                ))}
              </ul>
            </Reveal>
          </div>
          <Reveal delay={120}>
            <blockquote className="border-l-2 border-brand pl-4 text-sm text-pretty text-muted-foreground">
              <p className="mb-1 text-xs font-medium tracking-wide text-foreground uppercase">
                What candidates read before they start
              </p>
              {INTEGRITY_ASSURANCE}
            </blockquote>
          </Reveal>
        </div>
      </div>
    </Section>
  );
}
