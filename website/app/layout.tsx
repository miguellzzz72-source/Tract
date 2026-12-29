import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { MotionSync } from "@/components/motion/MotionSync";
import { SiteFooter } from "@/components/footer/SiteFooter";
import { SiteNav } from "@/components/nav/SiteNav";
import { motionScript } from "@/lib/motion-script";
import { site } from "@/site.config";
import { martian, mona } from "./fonts";
import "./globals.css";

/** Page-level fields come from lib/metadata.ts. */
export const metadata: Metadata = {
  metadataBase: new URL(site.url),
  title: { default: site.title, template: "%s | Tract" },
  description: site.description,
  applicationName: site.name,
};

export const viewport: Viewport = { themeColor: "#000000", colorScheme: "dark" };

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en" className={`${mona.variable} ${martian.variable}`} suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: motionScript }} />
      </head>
      <body>
        <a className="skip" href="#main">
          Skip to content
        </a>
        <SiteNav />
        <main id="main" tabIndex={-1}>
          {children}
        </main>
        <SiteFooter />
        <MotionSync />
      </body>
    </html>
  );
}
