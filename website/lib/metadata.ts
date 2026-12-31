import type { Metadata } from "next";
import { type Locale, shell } from "@/lib/shell";
import { site } from "@/site.config";

const images = {
  en: { url: "/og.png", width: 1200, height: 630, alt: "Tract. Close the day with every line explained." },
  pt: { url: "/og-pt.png", width: 1200, height: 630, alt: "Tract. O saldo bate. O dinheiro não." },
};

type Page = { title?: string; description: string; path: string; locale?: Locale };

/** Metadata for one page. Open Graph fields do not merge across segments, so each page gets the full set. */
export function pageMeta({ title, description, path, locale = "en" }: Page): Metadata {
  const shareTitle = title ? `${title} | ${site.name}` : shell[locale].title;
  const image = images[locale];
  return {
    ...(title ? { title } : {}),
    description,
    alternates: { canonical: path },
    openGraph: {
      type: "website",
      siteName: site.name,
      locale: locale === "pt" ? "pt_BR" : "en",
      url: path,
      title: shareTitle,
      description,
      images: [image],
    },
    twitter: { card: "summary_large_image", title: shareTitle, description, images: [image] },
  };
}
