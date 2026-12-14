import type { Metadata } from "next";
import { Bento } from "@/features/marketing/bento";
import { HERO, SITE } from "@/features/marketing/content";
import { CtaBand } from "@/features/marketing/cta-band";
import { Faq } from "@/features/marketing/faq";
import { Hero } from "@/features/marketing/hero";
import { MarketingFooter } from "@/features/marketing/marketing-footer";
import { MarketingNav } from "@/features/marketing/marketing-nav";
import { ProofStrip } from "@/features/marketing/proof-strip";
import { ReviewShowcase } from "@/features/marketing/review-showcase";
import { Steps } from "@/features/marketing/steps";
import { Trust } from "@/features/marketing/trust";
import { getMe } from "@/lib/session";

const title = `${SITE.name}: auto-graded coding tests for hiring engineers`;

export const metadata: Metadata = {
  title: { absolute: title },
  description: HERO.lead,
  openGraph: { title, description: HERO.lead, type: "website" },
  twitter: { card: "summary_large_image", title, description: HERO.lead },
};

export default async function HomePage() {
  // Signed-in recruiters see the same page, with "Open dashboard" instead of "Sign in".
  const signedIn = Boolean(await getMe().catch(() => null));
  return (
    <>
      <div id="top-sentinel" aria-hidden className="absolute top-0 h-px w-px" />
      <MarketingNav signedIn={signedIn} />
      <main id="content">
        <Hero signedIn={signedIn} />
        <div className="h-24 md:h-32" />
        <ProofStrip />
        <Steps />
        <Bento />
        <Trust />
        <ReviewShowcase />
        <Faq />
        <CtaBand signedIn={signedIn} />
      </main>
      <MarketingFooter />
    </>
  );
}
