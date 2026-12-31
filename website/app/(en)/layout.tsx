import type { ReactNode } from "react";
import { Shell, siteMetadata, siteViewport } from "@/components/shell/Shell";

export const metadata = siteMetadata("en");
export const viewport = siteViewport;

export default function EnglishLayout({ children }: { children: ReactNode }) {
  return <Shell locale="en">{children}</Shell>;
}
