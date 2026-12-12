import { Building2, Clock, Download, FolderOpen, ShieldCheck, WifiOff } from "lucide-react";
import type { ReactNode } from "react";
import { cn } from "@/lib/utils";
import { CodeResultTile } from "./code-result-tile";
import { FEATURES } from "./content";
import { ResultsPreview, TimelineList } from "./previews";
import { Reveal } from "./reveal";
import { Section } from "./section";
import { Spotlight } from "./spotlight";

function Tile({
  title,
  body,
  icon,
  visual,
  className,
  delay = 0,
}: {
  title: string;
  body: string;
  icon?: ReactNode;
  visual?: ReactNode;
  className?: string;
  delay?: number;
}) {
  return (
    <Reveal delay={delay} className={cn("h-full", className)}>
      <Spotlight className="flex h-full flex-col">
        {visual && <div className="relative border-b bg-muted/40 p-4">{visual}</div>}
        <div className="relative flex flex-1 flex-col gap-2 p-5">
          {icon && <span className="mb-1 text-brand">{icon}</span>}
          <h3 className="font-semibold">{title}</h3>
          <p className="text-sm text-pretty text-muted-foreground">{body}</p>
        </div>
      </Spotlight>
    </Reveal>
  );
}

const icon = "size-5";

export function Bento() {
  return (
    <Section
      id="features"
      eyebrow="Features"
      title="Everything a technical screen needs. Nothing it doesn't."
      lead="Built for recruiters who aren't engineers, and for the engineers who review the results."
    >
      <div className="grid gap-4 md:grid-cols-6">
        <Tile className="md:col-span-4" {...FEATURES.code} visual={<CodeResultTile />} />
        <Tile
          className="md:col-span-2"
          {...FEATURES.library}
          icon={<FolderOpen className={icon} />}
          delay={60}
          visual={
            <div aria-hidden className="flex flex-wrap gap-1.5">
              {["go", "backend", "algorithms", "http", "sql", "junior", "senior"].map((t) => (
                <span key={t} className="rounded-full border bg-background px-2 py-0.5 font-mono text-[11px] text-muted-foreground">
                  #{t}
                </span>
              ))}
            </div>
          }
        />
        <Tile
          className="md:col-span-3"
          {...FEATURES.results}
          icon={<Download className={icon} />}
          visual={
            <div className="pointer-events-none h-40 overflow-hidden rounded-lg border bg-card [mask-image:linear-gradient(to_bottom,black_60%,transparent)]">
              <div className="origin-top-left scale-[0.8] sm:w-[125%]">
                <ResultsPreview rows={4} />
              </div>
            </div>
          }
        />
        <Tile
          className="md:col-span-3"
          {...FEATURES.integrity}
          icon={<ShieldCheck className={icon} />}
          delay={60}
          visual={
            <div aria-hidden className="h-40 overflow-hidden rounded-lg border bg-card p-4">
              <TimelineList />
            </div>
          }
        />
        <Tile className="md:col-span-2" {...FEATURES.autosave} icon={<WifiOff className={icon} />} />
        <Tile className="md:col-span-2" {...FEATURES.timers} icon={<Clock className={icon} />} delay={60} />
        <Tile className="md:col-span-2" {...FEATURES.tenancy} icon={<Building2 className={icon} />} delay={120} />
      </div>
    </Section>
  );
}
