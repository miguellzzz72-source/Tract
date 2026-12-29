"use client";

import { useSyncExternalStore } from "react";
import { MOTION_KEY } from "./motion-script";

export type MotionChoice = "full" | "reduced";

const REDUCE = "(prefers-reduced-motion: reduce)";
const listeners = new Set<() => void>();
/** Used when storage is blocked, so the switch still works for this visit. */
let session: MotionChoice | null = null;

const flags = () => document.documentElement.dataset;

function stored(): MotionChoice | null {
  try {
    const value = localStorage.getItem(MOTION_KEY);
    return value === "full" || value === "reduced" ? value : session;
  } catch {
    return session;
  }
}

/** Keeps the reader at the same point of the same section when its height changes. */
function keepPlace(change: () => void) {
  const nav = document.querySelector("header")?.offsetHeight ?? 0;
  const here = Array.from(document.querySelectorAll("main > *, body > footer")).find(
    (el) => el.getBoundingClientRect().bottom > nav + 1,
  );
  const before = here?.getBoundingClientRect();
  /* The browser corrects the scroll too, later and by its own rule. Only one of the two may act. */
  const page = document.documentElement.style;
  page.overflowAnchor = "none";
  change();
  requestAnimationFrame(() => {
    requestAnimationFrame(() => page.removeProperty("overflow-anchor"));
    if (!here || !before) return;
    const after = here.getBoundingClientRect();
    const passed = (nav - before.top) / before.height;
    const target = before.top < nav ? nav - passed * after.height : before.top;
    window.scrollBy({ top: after.top - target, behavior: "instant" });
  });
}

function apply() {
  const choice = stored();
  const reduce = matchMedia(REDUCE).matches;
  const next = choice ?? (reduce ? "reduced" : "full");
  if (choice || !reduce) delete flags().motionAsk;
  else flags().motionAsk = "";
  if (flags().motion === next) return;
  keepPlace(() => {
    flags().motion = next;
    listeners.forEach((l) => l());
  });
}

export function setMotion(choice: MotionChoice) {
  session = choice;
  try {
    localStorage.setItem(MOTION_KEY, choice);
  } catch {
    /* Private modes can refuse storage. The choice then lasts for this visit. */
  }
  apply();
}

/** Follows the operating system and other tabs. Called once, from the layout. */
export function watchMotion() {
  flags().live = "";
  apply();
  const system = matchMedia(REDUCE);
  const onStorage = (e: StorageEvent) => {
    if (e.key !== MOTION_KEY && e.key !== null) return;
    session = null;
    apply();
  };
  system.addEventListener("change", apply);
  window.addEventListener("storage", onStorage);
  return () => {
    system.removeEventListener("change", apply);
    window.removeEventListener("storage", onStorage);
  };
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** True when the page may move. Everything animated depends on this one value. */
export const useMotion = () =>
  useSyncExternalStore(
    subscribe,
    () => flags().motion === "full",
    () => false,
  );
