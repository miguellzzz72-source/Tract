import { ArticleList } from "@/components/articles/ArticleList";
import { words } from "@/components/articles/words";
import { articlesHome } from "@/lib/articles";
import { pageMeta } from "@/lib/metadata";

export const metadata = pageMeta({ title: "Artigos", description: words.pt.lead, path: articlesHome.pt, locale: "pt", paths: articlesHome });

export default function Articles() {
  return <ArticleList locale="pt" />;
}
