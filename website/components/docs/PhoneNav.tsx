"use client";

import { useRef } from "react";
import styles from "./Docs.module.css";
import { SideNav } from "./SideNav";

/** On a phone the pages are behind one bar that says which one is open. */
export function PhoneNav({ group, name }: { group: string; name: string }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const close = () => dialog.current?.close();
  return (
    <div className={styles.phone}>
      <button type="button" aria-haspopup="dialog" onClick={() => dialog.current?.showModal()}>
        <span>{group}</span>
        <b>{name}</b>
      </button>
      <dialog ref={dialog} className={styles.sheet} aria-label="Páginas da documentação" onClick={(e) => e.target === dialog.current && close()}>
        <div>
          <div className={styles.sheetHead}>
            <b>Documentação</b>
            <button type="button" onClick={close}>
              Fechar
            </button>
          </div>
          <nav aria-label="Páginas da documentação">
            <SideNav onClick={close} />
          </nav>
        </div>
      </dialog>
    </div>
  );
}
