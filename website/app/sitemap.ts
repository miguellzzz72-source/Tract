import type { MetadataRoute } from "next";
import { pricingHref, site, startHref, tryHref } from "@/site.config";

export const dynamic = "force-static";

export default function sitemap(): MetadataRoute.Sitemap {
  return ["/", "/precos/", "/privacidade/", "/en/", pricingHref, startHref, tryHref].map((path) => ({ url: `${site.url}${path}` }));
}
