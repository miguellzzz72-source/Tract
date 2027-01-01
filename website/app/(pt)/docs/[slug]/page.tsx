import { DocPage } from "@/components/docs/DocPage";
import { docOf } from "@/lib/docs/content";
import { hrefOf, pages } from "@/lib/docs/nav";
import { pageMeta } from "@/lib/metadata";

type Props = { params: Promise<{ slug: string }> };

export const dynamicParams = false;
export const generateStaticParams = () => pages.filter((p) => p.slug).map(({ slug }) => ({ slug }));

export async function generateMetadata({ params }: Props) {
  const { slug } = await params;
  const page = pages.find((p) => p.slug === slug);
  if (!page) return {};
  const { title, lead } = docOf(page);
  return pageMeta({ title, description: lead, path: hrefOf(slug), locale: "pt" });
}

export default async function Doc({ params }: Props) {
  return <DocPage slug={(await params).slug} />;
}
