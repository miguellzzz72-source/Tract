import { ArticlePage } from "@/components/articles/ArticlePage";
import { articleOf, slugsOf } from "@/lib/articles";
import { pageMeta } from "@/lib/metadata";

type Props = { params: Promise<{ slug: string }> };

export const dynamicParams = false;
export const generateStaticParams = () => slugsOf("en").map((slug) => ({ slug }));

export async function generateMetadata({ params }: Props) {
  const { title, lead, href, paths } = articleOf("en", (await params).slug);
  return pageMeta({ title, description: lead, path: href, locale: "en", paths });
}

export default async function Article({ params }: Props) {
  return <ArticlePage locale="en" slug={(await params).slug} />;
}
