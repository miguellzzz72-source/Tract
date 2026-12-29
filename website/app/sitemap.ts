import type { MetadataRoute } from "next";
import { pricingHref, site, startHref } from "@/site.config";

export const dynamic = "force-static";

export default function sitemap(): MetadataRoute.Sitemap {
  return ["/", pricingHref, startHref].map((path) => ({ url: `${site.url}${path}` }));
}
