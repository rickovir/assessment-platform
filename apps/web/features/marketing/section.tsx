import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

/** A landing page section: eyebrow, h2 and lead, then content. `id` is the anchor the nav links to. */
export function Section({
  id,
  eyebrow,
  title,
  lead,
  children,
  className,
  align = "center",
}: {
  id: string;
  eyebrow: string;
  title: string;
  lead?: string;
  children: ReactNode;
  className?: string;
  align?: "center" | "left";
}) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className={cn("scroll-mt-20 py-24 md:py-32", className)}>
      <div className="mx-auto max-w-6xl px-6">
        <header className={cn("max-w-2xl", align === "center" && "mx-auto text-center")}>
          <p className="text-xs font-semibold tracking-widest text-brand uppercase">{eyebrow}</p>
          <h2 id={`${id}-title`} className="mt-3 text-3xl font-semibold tracking-tight text-balance md:text-5xl">
            {title}
          </h2>
          {lead && <p className="mt-4 text-lg text-pretty text-muted-foreground">{lead}</p>}
        </header>
        <div className="mt-12 md:mt-16">{children}</div>
      </div>
    </section>
  );
}
