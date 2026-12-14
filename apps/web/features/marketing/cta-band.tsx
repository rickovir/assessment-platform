import Link from "next/link";
import { Button } from "@/components/ui/button";
import { CTA, PHOTOS, REQUEST_ACCESS_HREF } from "./content";
import { Grain } from "./hero";
import { Photo } from "./photo";

export function CtaBand({ signedIn }: { signedIn: boolean }) {
  return (
    <section aria-labelledby="cta-title" className="mx-auto max-w-6xl px-6 pb-24 md:pb-32">
      <div className="relative isolate overflow-hidden rounded-2xl bg-brand p-px">
        <div className="relative isolate overflow-hidden rounded-[calc(1rem-1px)] bg-zinc-950 px-6 py-20 text-center md:py-28">
          {/* Duotone: the photo in luminosity over the brand colour, darkened for contrast. */}
          <div aria-hidden className="absolute inset-0 -z-10 bg-brand">
            <Photo photo={PHOTOS.cta} decorative sizes="(min-width: 1152px) 1152px, 100vw" className="opacity-60 mix-blend-luminosity" />
            <div className="absolute inset-0 bg-zinc-950/60" />
            <div className="absolute inset-0 bg-[radial-gradient(60%_80%_at_50%_0%,color-mix(in_oklch,var(--color-brand)_45%,transparent),transparent)]" />
          </div>
          <Grain />
          <h2 id="cta-title" className="mx-auto max-w-2xl text-3xl font-semibold tracking-tight text-balance text-white md:text-5xl">
            {CTA.title}
          </h2>
          <p className="mx-auto mt-4 max-w-xl text-lg text-white/75">{CTA.lead}</p>
          <div className="mt-10 flex flex-col justify-center gap-3 sm:flex-row">
            <Button asChild size="xl" className="bg-white text-zinc-950 hover:bg-white/90">
              <a href={REQUEST_ACCESS_HREF}>Request access</a>
            </Button>
            <Button
              asChild
              size="xl"
              variant="outline"
              className="border-white/25 bg-transparent text-white hover:bg-white/10 hover:text-white"
            >
              <Link href={signedIn ? "/dashboard" : "/login"}>{signedIn ? "Open dashboard" : "Sign in"}</Link>
            </Button>
          </div>
        </div>
      </div>
    </section>
  );
}
