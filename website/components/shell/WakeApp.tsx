"use client";

import { useEffect } from "react";
import { appUrl } from "@/site.config";

/**
 * The app may be asleep on its host, and waking it takes most of a minute. Asking for its
 * health while the visitor reads means it is up by the time they press the button. Nothing
 * about the visitor is sent, and the answer is not read. Renders nothing.
 */
export function WakeApp() {
  useEffect(() => {
    fetch(new URL("/health", appUrl), { mode: "no-cors", credentials: "omit", cache: "no-store" }).catch(() => {});
  }, []);
  return null;
}
