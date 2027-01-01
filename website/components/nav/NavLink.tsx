"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

type Props = { href: string; within?: boolean; onClick?: () => void; children: ReactNode };

/**
 * A link that knows when it points at the open page. Links to a section of the home page never do.
 * With `within`, it also stands for the pages under it.
 */
export function NavLink({ href, within, onClick, children }: Props) {
  const path = usePathname().replace(/\/?$/, "/");
  const current = path === href || (within && path.startsWith(href));
  return (
    <Link href={href} onClick={onClick} aria-current={current ? "page" : undefined}>
      {children}
    </Link>
  );
}
