/** The first lines of a file, so the visitor can see that it is the right one. */
export type Peek =
  | { kind: "table"; header: string[]; rows: string[][]; hidden: number }
  | { kind: "text"; lines: string[] }
  | { kind: "sheet" };

const ROWS = 5;
const COLUMNS = 4;
const HEAD_BYTES = 16_384;

function decode(bytes: Uint8Array) {
  if (bytes[0] === 0xff && bytes[1] === 0xfe) return new TextDecoder("utf-16le").decode(bytes);
  /* The cut may fall inside a character, so only the text before it has to be valid. */
  const text = new TextDecoder("utf-8").decode(bytes);
  return text.slice(0, -1).includes("\uFFFD") ? new TextDecoder("windows-1252").decode(bytes) : text;
}

/** Good enough to look at. The engine has its own reader and never sees this. */
function cells(line: string, separator: string) {
  const out: string[] = [];
  let cell = "";
  let quoted = false;
  for (const c of line) {
    if (c === '"') quoted = !quoted;
    else if (c === separator && !quoted) {
      out.push(cell.trim());
      cell = "";
    } else cell += c;
  }
  return [...out, cell.trim()];
}

export async function peek(file: File): Promise<Peek> {
  const bytes = new Uint8Array(await file.slice(0, HEAD_BYTES).arrayBuffer());
  const isZip = bytes[0] === 0x50 && bytes[1] === 0x4b;
  const isOle = bytes[0] === 0xd0 && bytes[1] === 0xcf;
  if (isZip || isOle) return { kind: "sheet" };

  const lines = decode(bytes)
    .replace(/^\uFEFF/, "")
    .split(/\r\n|\r|\n/)
    .filter((l) => l.trim())
    .slice(0, ROWS + 1);
  const first = lines[0] ?? "";
  const [separator, count] = [";", ",", "\t"]
    .map((s) => [s, cells(first, s).length] as const)
    .reduce((a, b) => (b[1] > a[1] ? b : a));
  if (count < 2 || /^\s*[[{<]/.test(first)) return { kind: "text", lines };

  const [header = [], ...rows] = lines.map((l) => cells(l, separator).slice(0, COLUMNS));
  return { kind: "table", header, rows, hidden: Math.max(0, count - COLUMNS) };
}

export function size(file: File) {
  if (file.size < 1024) return `${file.size} bytes`;
  const kb = file.size / 1024;
  return kb < 1024 ? `${Math.round(kb)} KB` : `${(kb / 1024).toFixed(1)} MB`;
}
