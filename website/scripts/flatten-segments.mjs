/*
 * Next names prefetch files `__next.<route>.__PAGE__.txt`. On Windows its export step leaves
 * the path separator in, so they land in a folder the browser never asks for and every
 * prefetch is a 404. This renames them. On Linux and macOS there is nothing to do.
 */
import { readdirSync, renameSync, rmdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const out = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "out");

function flatten(parent, dir) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const from = path.join(dir, entry.name);
    if (entry.isDirectory()) flatten(parent, from);
    else renameSync(from, path.join(parent, path.relative(parent, from).split(path.sep).join(".")));
  }
  rmdirSync(dir);
}

for (const entry of readdirSync(out, { recursive: true, withFileTypes: true })) {
  const isTop = entry.isDirectory() && entry.name.startsWith("__next.");
  if (isTop) flatten(entry.parentPath, path.join(entry.parentPath, entry.name));
}
