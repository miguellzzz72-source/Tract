import { ArticleList } from "@/components/articles/ArticleList";
import { words } from "@/components/articles/words";
import { articlesHome } from "@/lib/articles";
import { pageMeta } from "@/lib/metadata";

export const metadata = pageMeta({ title: "Articles", description: words.en.lead, path: articlesHome.en, locale: "en", paths: articlesHome });

export default function Articles() {
  return <ArticleList locale="en" />;
}
