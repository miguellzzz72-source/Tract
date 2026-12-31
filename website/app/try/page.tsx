import { Bench } from "@/components/try/Bench";
import { pageMeta } from "@/lib/metadata";
import { tryHref } from "@/site.config";

export const metadata = pageMeta({
  title: "Try it in your browser",
  description: "Reconcile a statement against a ledger in your browser. Nothing is uploaded.",
  path: tryHref,
});

export default function Try() {
  return <Bench />;
}
