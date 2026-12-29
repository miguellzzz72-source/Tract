import type { Metadata } from "next";
import { site } from "@/site.config";

const image = { url: "/og.png", width: 1200, height: 630, alt: "Tract. Close the day with every line explained." };

type Page = { title?: string; description: string; path: string };

/** Metadata for one page. Open Graph fields do not merge across segments, so each page gets the full set. */
export function pageMeta({ title, description, path }: Page): Metadata {
  const shareTitle = title ? `${title} | ${site.name}` : site.title;
  return {
    ...(title ? { title } : {}),
    description,
    alternates: { canonical: path },
    openGraph: {
      type: "website",
      siteName: site.name,
      locale: "en",
      url: path,
      title: shareTitle,
      description,
      images: [image],
    },
    twitter: { card: "summary_large_image", title: shareTitle, description, images: [image] },
  };
}
