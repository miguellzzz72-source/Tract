import type { ReactNode } from "react";
import { Shell, siteMetadata, siteViewport } from "@/components/shell/Shell";
import { WakeApp } from "@/components/shell/WakeApp";

export const metadata = siteMetadata("pt");
export const viewport = siteViewport;

export default function PortugueseLayout({ children }: { children: ReactNode }) {
  return (
    <Shell locale="pt">
      {children}
      <WakeApp />
    </Shell>
  );
}
