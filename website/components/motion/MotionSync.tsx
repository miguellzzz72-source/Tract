"use client";

import { useEffect } from "react";
import { watchMotion } from "@/lib/motion-preference";

/** Keeps the page in step with the system setting and with other tabs. Renders nothing. */
export function MotionSync() {
  useEffect(watchMotion, []);
  return null;
}
