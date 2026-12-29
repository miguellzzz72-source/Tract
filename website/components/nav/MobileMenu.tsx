"use client";

import { useEffect, useRef, useState } from "react";
import { Mark } from "@/components/brand/Mark";
import { MotionSwitch } from "@/components/motion/MotionSwitch";
import { Button } from "@/components/ui/Button";
import { navLinks, site, startHref } from "@/site.config";
import { NavLink } from "./NavLink";
import styles from "./MobileMenu.module.css";

/** A native modal dialog: focus trap, Escape and inert background come from the platform. */
export function MobileMenu() {
  const dialog = useRef<HTMLDialogElement>(null);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    const wide = matchMedia("(min-width: 56rem)");
    const close = () => {
      if (wide.matches) dialog.current?.close();
    };
    wide.addEventListener("change", close);
    return () => wide.removeEventListener("change", close);
  }, []);

  useEffect(() => {
    document.documentElement.style.overflow = open ? "hidden" : "";
    return () => {
      document.documentElement.style.overflow = "";
    };
  }, [open]);

  const show = () => {
    dialog.current?.showModal();
    setOpen(true);
  };

  /* Unlock first, so an anchor link can scroll in the same click. */
  const hide = () => {
    document.documentElement.style.overflow = "";
    dialog.current?.close();
  };

  return (
    <>
      <button
        type="button"
        className={styles.toggle}
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-label="Open menu"
        onClick={show}
      >
        <span className={styles.icon} />
      </button>
      <dialog
        ref={dialog}
        className={styles.menu}
        data-ground="black"
        aria-label="Menu"
        onClose={() => setOpen(false)}
      >
        <div className={styles.top}>
          <Mark className={styles.mark} />
          <button type="button" className={styles.toggle} aria-label="Close menu" onClick={hide}>
            <span className={styles.icon} />
          </button>
        </div>
        <nav aria-label="Main">
          <ul>
            {navLinks.map((l) => (
              <li key={l.href}>
                <NavLink href={l.href} onClick={hide}>
                  {l.label}
                </NavLink>
              </li>
            ))}
            <li>
              <a href={site.repo}>GitHub</a>
            </li>
          </ul>
        </nav>
        <div className={styles.foot}>
          <MotionSwitch />
          <p>Free to evaluate and for small production use. Above 300 lines a month needs a commercial licence.</p>
          <Button href={startHref}>Get started</Button>
        </div>
      </dialog>
    </>
  );
}
