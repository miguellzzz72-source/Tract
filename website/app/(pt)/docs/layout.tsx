import type { ReactNode } from "react";
import docs from "@/components/docs/Docs.module.css";
import { Search } from "@/components/docs/Search";
import { SideNav } from "@/components/docs/SideNav";

export default function DocsLayout({ children }: { children: ReactNode }) {
  return (
    <div className={docs.docs} data-ground="black">
      <div className={docs.side}>
        <div className={docs.find}>
          <Search />
        </div>
        <nav aria-label="Documentação">
          <SideNav />
        </nav>
      </div>
      <div className={docs.main}>{children}</div>
    </div>
  );
}
