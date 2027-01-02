"use client";

import { useEffect, useRef, useState } from "react";
import { Mark } from "@/components/brand/Mark";
import { MotionSwitch } from "@/components/motion/MotionSwitch";
import { Button } from "@/components/ui/Button";
import { type Locale, shell } from "@/lib/shell";
import { NavLink } from "./NavLink";
import styles from "./MobileMenu.module.css";

/** A native modal dialog: focus trap, Escape and inert background come from the platform. */
export function MobileMenu({ locale }: { locale: Locale }) {
  const text = shell[locale];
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
        aria-label={text.menu.open}
        onClick={show}
      >
        <span className={styles.icon} />
      </button>
      <dialog
        ref={dialog}
        className={styles.menu}
        data-ground="black"
        aria-label={text.menu.name}
        onClose={() => setOpen(false)}
      >
        <div className={styles.top}>
          <Mark className={styles.mark} />
          <button type="button" className={styles.toggle} aria-label={text.menu.close} onClick={hide}>
            <span className={styles.icon} />
          </button>
        </div>
        <nav aria-label={text.navLabel}>
          <ul>
            {text.nav.map((l) => (
              <li key={l.href}>
                <NavLink href={l.href} within={l.within} onClick={hide}>
                  {l.label}
                </NavLink>
              </li>
            ))}
            <li>
              <a href={text.signIn.href}>{text.signIn.label}</a>
            </li>
            <li>
              <NavLink href={text.other.href} onClick={hide}>
                {text.other.label}
              </NavLink>
            </li>
          </ul>
        </nav>
        <div className={styles.foot}>
          <MotionSwitch label={text.motion} />
          <p>{text.menu.note}</p>
          <Button href={text.action.href}>{text.action.label}</Button>
        </div>
      </dialog>
    </>
  );
}
