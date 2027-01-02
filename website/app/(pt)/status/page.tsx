import { Standing } from "@/components/status/Standing";
import { pageMeta } from "@/lib/metadata";

export const metadata = pageMeta({
  title: "Está no ar?",
  description: "Se o Tract responde agora, e como foram os últimos 90 dias, medido a cada cinco minutos.",
  path: "/status/",
  locale: "pt",
});

export default function Status() {
  return <Standing />;
}
