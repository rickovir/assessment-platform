import type { MetadataRoute } from "next";
import { SITE } from "@/features/marketing/content";

// Only the public landing page is for search engines; candidate links and the dashboard are not.
export default function robots(): MetadataRoute.Robots {
  return {
    rules: { userAgent: "*", allow: "/$", disallow: ["/t/", "/dashboard", "/library", "/tests", "/login"] },
    sitemap: `${SITE.url}/sitemap.xml`,
  };
}
