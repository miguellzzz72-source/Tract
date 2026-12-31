import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { martian, mona } from "@/app/fonts";
import "@/app/globals.css";
import { MotionSync } from "@/components/motion/MotionSync";
import { SiteFooter } from "@/components/footer/SiteFooter";
import { SiteNav } from "@/components/nav/SiteNav";
import { motionScript } from "@/lib/motion-script";
import { type Locale, shell } from "@/lib/shell";
import { site } from "@/site.config";

/** Page-level fields come from lib/metadata.ts. */
export const siteMetadata = (locale: Locale): Metadata => ({
  metadataBase: new URL(site.url),
  title: { default: shell[locale].title, template: "%s | Tract" },
  description: shell[locale].description,
  applicationName: site.name,
});

export const siteViewport: Viewport = { themeColor: "#000000", colorScheme: "dark" };

/** The whole document around a page. Each language has its own root layout, so `lang` is right in the file itself. */
export function Shell({ locale, children }: { locale: Locale; children: ReactNode }) {
  const text = shell[locale];
  return (
    <html lang={text.lang} className={`${mona.variable} ${martian.variable}`} suppressHydrationWarning>
      {/* This is a root layout kept outside app/, where the rule cannot tell. */}
      {/* eslint-disable-next-line @next/next/no-head-element */}
      <head>
        <script dangerouslySetInnerHTML={{ __html: motionScript }} />
      </head>
      <body>
        <a className="skip" href="#main">
          {text.skip}
        </a>
        <SiteNav locale={locale} />
        <main id="main" tabIndex={-1}>
          {children}
        </main>
        <SiteFooter locale={locale} />
        <MotionSync />
      </body>
    </html>
  );
}
