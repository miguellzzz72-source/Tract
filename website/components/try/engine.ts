/** The matching engine, compiled to WebAssembly. scripts/build-wasm.sh writes both files. */
const SCRIPT = "/try/wasm_exec.js";
const ENGINE = "/try/tract-reconcile.wasm";

type GoRuntime = { importObject: WebAssembly.Imports; run(instance: WebAssembly.Instance): Promise<void> };

declare global {
  interface Window {
    Go?: new () => GoRuntime;
    tractReconcile?: (statementName: string, statement: Uint8Array, ledgerName: string, ledger: Uint8Array) => string;
  }
}

export type Summary = { statementLines: number; ledgerEntries: number; matched: number; cases: number };
export type Outcome = { ok: true; html: string; summary: Summary } | { ok: false; error: string };

let loading: Promise<void> | null = null;

function addScript() {
  return new Promise<void>((resolve, reject) => {
    const script = document.createElement("script");
    script.src = SCRIPT;
    script.onload = () => resolve();
    script.onerror = () => reject(new Error("runtime"));
    document.head.append(script);
  });
}

async function start() {
  const [bytes] = await Promise.all([
    fetch(ENGINE).then((r) => {
      if (!r.ok) throw new Error("engine");
      return r.arrayBuffer();
    }),
    window.Go ? undefined : addScript(),
  ]);
  if (!window.Go) throw new Error("runtime");
  const go = new window.Go();
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  /* It keeps running and leaves tractReconcile on window. */
  void go.run(instance);
}

/** Safe to call early and often. A failed load is forgotten, so the next call tries again. */
export function loadEngine() {
  loading ??= start().catch((error: unknown) => {
    loading = null;
    throw error;
  });
  return loading;
}

const bytesOf = async (file: File) => new Uint8Array(await file.arrayBuffer());

export async function reconcile(statement: File, ledger: File): Promise<Outcome> {
  const [a, b] = await Promise.all([bytesOf(statement), bytesOf(ledger), loadEngine()]);
  if (!window.tractReconcile) throw new Error("engine");
  return JSON.parse(window.tractReconcile(statement.name, a, ledger.name, b)) as Outcome;
}
