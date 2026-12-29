import type { CSSProperties } from "react";

/** Place in a sequence, read by styles/enter.css. `at` is a delay in milliseconds before the first. */
export const order = (i: number, at?: number) =>
  ({ "--i": i, ...(at === undefined ? null : { "--at": `${at}ms` }) }) as CSSProperties;
