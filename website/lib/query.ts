"use client";

import { useCallback, useSyncExternalStore } from "react";

/* Values changed on this visit. The address bar follows a moment later, because browsers limit how often it may change. */
const changed = new Map<string, string>();
const listeners = new Set<() => void>();
let timer: ReturnType<typeof setTimeout> | undefined;

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function writeAddress(path: string) {
  if (location.pathname !== path) return;
  const url = new URL(location.href);
  changed.forEach((value, name) => url.searchParams.set(name, value));
  history.replaceState(history.state, "", url);
}

/** A value kept in the query string, so a link to the page reproduces what is on it. */
export function useQuery(name: string, fallback: string): [string, (value: string) => void] {
  const value = useSyncExternalStore(
    subscribe,
    () => changed.get(name) ?? new URLSearchParams(location.search).get(name) ?? fallback,
    () => fallback,
  );
  const set = useCallback(
    (next: string) => {
      changed.set(name, next);
      listeners.forEach((l) => l());
      clearTimeout(timer);
      timer = setTimeout(writeAddress, 300, location.pathname);
    },
    [name],
  );
  return [value, set];
}
