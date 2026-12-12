import { ChevronDown } from "lucide-react";
import { FAQ } from "./content";
import { Section } from "./section";

export function Faq() {
  return (
    <Section id="faq" eyebrow="FAQ" title="Questions recruiters ask us.">
      <div className="mx-auto max-w-3xl divide-y border-y">
        {FAQ.map((f) => (
          // name= makes it an exclusive accordion where supported; elsewhere they open independently.
          <details key={f.q} name="faq" className="group">
            <summary className="flex min-h-14 cursor-pointer list-none items-center justify-between gap-4 rounded-md py-4 text-left font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand [&::-webkit-details-marker]:hidden">
              {f.q}
              <ChevronDown
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground transition-transform duration-200 group-open:rotate-180"
              />
            </summary>
            <p className="pb-5 text-pretty text-muted-foreground">{f.a}</p>
          </details>
        ))}
      </div>
    </Section>
  );
}
