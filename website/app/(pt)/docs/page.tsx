import { DocPage } from "@/components/docs/DocPage";
import { docsHome } from "@/lib/docs/nav";
import { pageMeta } from "@/lib/metadata";

export const metadata = pageMeta({
  title: "Desenvolvedores",
  description: "A documentação do Tract em português: registre vendas, confira extratos e receba avisos pela API, com exemplos em seis linguagens.",
  path: docsHome,
  locale: "pt",
});

export default function DocsHome() {
  return <DocPage slug="" />;
}
