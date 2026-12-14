import type { MetadataRoute } from "next";
import { SITE } from "@/features/marketing/content";

// The landing page is the only public, indexable page (see robots.ts).
export default function sitemap(): MetadataRoute.Sitemap {
  return [{ url: `${SITE.url}/`, changeFrequency: "monthly", priority: 1 }];
}
