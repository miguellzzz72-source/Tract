import { createHash } from "node:crypto";

/**
 * A five-entry chain, hashed at build time with the formula in ../model/chain.go:
 * SHA-256 of the previous hash and the sealed fields, joined with "|". Server only.
 */
const GENESIS = "0".repeat(64);

const entries = [
  { id: "txn_4471", from: "bln_psp", to: "bln_orders", ref: "PED-4471", cents: 128490, at: "2026-04-14T09:12:04Z" },
  { id: "txn_4473", from: "bln_psp", to: "bln_orders", ref: "PED-4473", cents: 8990, at: "2026-04-14T09:40:31Z" },
  { id: "txn_4472", from: "bln_psp", to: "bln_orders", ref: "PED-4472", cents: 34200, at: "2026-04-14T10:05:17Z" },
  { id: "txn_0093", from: "bln_orders", to: "bln_seller", ref: "PAY-0093", cents: 190000, at: "2026-04-14T14:22:50Z" },
  { id: "txn_4476", from: "bln_psp", to: "bln_orders", ref: "PED-4476", cents: 47550, at: "2026-04-14T16:58:09Z" },
];

type Entry = (typeof entries)[number];

const amount = (cents: number) => (cents / 100).toLocaleString("en-US", { minimumFractionDigits: 2 });

function seal(prev: string, e: Entry) {
  const fields = [prev, e.id, e.from, e.to, String(e.cents / 100), String(e.cents), "BRL", "APPLIED", e.ref, e.at];
  return createHash("sha256").update(fields.join("|")).digest("hex");
}

export type ChainRow = {
  seq: number;
  id: string;
  ref: string;
  amount: string;
  hash: string;
  /** The same entry with its amount multiplied by ten, and the hash that produces. */
  forgedAmount: string;
  forgedHash: string;
};

export function buildChain(): ChainRow[] {
  let prev = GENESIS;
  return entries.map((e, i) => {
    const forged = { ...e, cents: e.cents * 10 };
    const row = {
      seq: i + 1,
      id: e.id,
      ref: e.ref,
      amount: amount(e.cents),
      hash: seal(prev, e),
      forgedAmount: amount(forged.cents),
      forgedHash: seal(prev, forged),
    };
    prev = row.hash;
    return row;
  });
}
