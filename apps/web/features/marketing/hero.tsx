import { ArrowRight } from "lucide-react";
import Link from "next/link";
import { Button } from "@/components/ui/button";
import { BrowserFrame } from "./browser-frame";
import { HERO, PHOTOS, REQUEST_ACCESS_HREF } from "./content";
import { Photo } from "./photo";
import { ResultsPreview } from "./previews";

export function Hero({ signedIn }: { signedIn: boolean }) {
  return (
    <section aria-labelledby="hero-title" className="relative isolate overflow-hidden bg-background pt-16 md:pt-24">
      {/* Background: photo under a strong fade, a faint grid, a brand glow and grain. All decorative. */}
      <div aria-hidden className="absolute inset-x-0 top-0 -z-10 h-[70vh] min-h-[520px]">
        {/* A night photo: faint texture in light mode, the visible city at night in dark mode. */}
        <Photo
          photo={PHOTOS.hero}
          sizes="100vw"
          preload
          decorative
          className="opacity-15 grayscale dark:opacity-90 dark:grayscale-0"
        />
        <div className="absolute inset-0 bg-gradient-to-b from-background/60 via-background/85 to-background dark:from-background/20 dark:via-background/65" />
        <div className="absolute inset-0 bg-[linear-gradient(to_right,var(--color-border)_1px,transparent_1px),linear-gradient(to_bottom,var(--color-border)_1px,transparent_1px)] [mask-image:radial-gradient(60%_60%_at_50%_30%,black,transparent)] bg-[size:48px_48px] opacity-60" />
      </div>
      <div
        aria-hidden
        className="absolute top-[38%] left-1/2 -z-10 h-[480px] w-[900px] max-w-[120vw] -translate-x-1/2 rounded-full bg-brand/20 blur-3xl"
      />
      <Grain />

      <div className="mx-auto max-w-6xl px-6 text-center">
        <a
          href="#candidates"
          className="inline-flex animate-[fade-up_.6s_ease-out_both] items-center gap-2 rounded-full border bg-background/60 px-3 py-1 text-xs text-muted-foreground backdrop-blur transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand"
        >
          <span className="rounded-full bg-brand px-1.5 py-0.5 text-[10px] font-semibold text-brand-foreground">New</span>
          {HERO.pill}
          <ArrowRight aria-hidden className="size-3" />
        </a>
        <h1
          id="hero-title"
          className="mx-auto mt-6 max-w-4xl animate-[fade-up_.6s_.05s_ease-out_both] text-5xl font-semibold tracking-tight text-balance md:text-7xl"
        >
          {HERO.title}
        </h1>
        <p className="mx-auto mt-6 max-w-2xl animate-[fade-up_.6s_.1s_ease-out_both] text-lg text-pretty text-muted-foreground md:text-xl">
          {HERO.lead}
        </p>
        <div className="mt-10 flex animate-[fade-up_.6s_.15s_ease-out_both] flex-col justify-center gap-3 sm:flex-row">
          <Button asChild size="xl">
            <a href={REQUEST_ACCESS_HREF}>Request access</a>
          </Button>
          <Button asChild size="xl" variant="outline" className="bg-background/60 backdrop-blur">
            <Link href={signedIn ? "/dashboard" : "/login"}>
              {signedIn ? "Open dashboard" : "Sign in"} <ArrowRight aria-hidden className="size-4" />
            </Link>
          </Button>
        </div>
      </div>

      <div className="mx-auto mt-16 max-w-6xl animate-[scale-in_.8s_.2s_ease-out_both] px-6 md:mt-20">
        <figure>
          <BrowserFrame path="/tests/backend-engineer-go/results" glow>
            <ResultsPreview />
          </BrowserFrame>
          <figcaption className="sr-only">
            The results table for a Backend Engineer test: each candidate&apos;s score, pass or fail, module scores,
            integrity flags and rating.
          </figcaption>
        </figure>
      </div>
    </section>
  );
}

/** 3% SVG noise, so gradients don't band. */
export function Grain() {
  return (
    <div
      aria-hidden
      className="pointer-events-none absolute inset-0 -z-10 opacity-[0.03] mix-blend-overlay dark:opacity-[0.05]"
      style={{
        backgroundImage:
          "url(\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='160' height='160'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='.8' numOctaves='3' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)'/%3E%3C/svg%3E\")",
      }}
    />
  );
}
