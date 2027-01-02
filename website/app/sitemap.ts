import type { MetadataRoute } from "next";
import { allArticles, articlesHome } from "@/lib/articles";
import { hrefOf, pages } from "@/lib/docs/nav";
import { pilotHref, pricingHref, site, startHref, tryHref } from "@/site.config";

export const dynamic = "force-static";

export default function sitemap(): MetadataRoute.Sitemap {
  return ["/", "/precos/", "/privacidade/", "/status/", "/en/", pricingHref, pilotHref, startHref, tryHref, articlesHome.pt, articlesHome.en, ...[...allArticles("pt"), ...allArticles("en")].map((a) => a.href), ...pages.map((p) => hrefOf(p.slug))].map((path) => ({ url: `${site.url}${path}` }));
}
