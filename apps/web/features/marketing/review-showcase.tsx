import { BrowserFrame } from "./browser-frame";
import { REVIEW } from "./content";
import { AttemptPreview, ResultsPreview } from "./previews";
import { Reveal } from "./reveal";
import { Section } from "./section";

export function ReviewShowcase() {
  return (
    <Section id="review" eyebrow={REVIEW.eyebrow} title={REVIEW.title} lead={REVIEW.lead} className="bg-muted/40">
      <div className="relative">
        {/* The results table sits behind, the attempt detail in front, offset (desktop only). */}
        <div aria-hidden data-decorative className="pointer-events-none absolute top-0 left-0 hidden w-[70%] opacity-60 lg:block">
          <BrowserFrame path="/tests/backend-engineer-go/results">
            <ResultsPreview rows={3} />
          </BrowserFrame>
        </div>
        <Reveal className="relative lg:ml-[22%] lg:pt-24">
          <figure>
            <BrowserFrame path="/tests/backend-engineer-go/candidates/rina-wijaya">
              <AttemptPreview />
            </BrowserFrame>
            <figcaption className="sr-only">
              An attempt: the candidate&apos;s Go code, the result of each test case, integrity events on a timeline, and
              the reviewer&apos;s rating and notes.
            </figcaption>
          </figure>
        </Reveal>
      </div>
      <ul className="mt-12 grid gap-6 sm:grid-cols-3">
        {REVIEW.callouts.map((c, i) => (
          <li key={c.title}>
            <Reveal delay={i * 60} className="border-t pt-4">
              <h3 className="font-semibold">{c.title}</h3>
              <p className="mt-1 text-sm text-muted-foreground">{c.body}</p>
            </Reveal>
          </li>
        ))}
      </ul>
    </Section>
  );
}
