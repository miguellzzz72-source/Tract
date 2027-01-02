import type { MetadataRoute } from "next";
import { hrefOf, pages } from "@/lib/docs/nav";
import { pilotHref, pricingHref, site, startHref, tryHref } from "@/site.config";

export const dynamic = "force-static";

export default function sitemap(): MetadataRoute.Sitemap {
  return ["/", "/precos/", "/privacidade/", "/en/", pricingHref, pilotHref, startHref, tryHref, ...pages.map((p) => hrefOf(p.slug))].map((path) => ({ url: `${site.url}${path}` }));
}
