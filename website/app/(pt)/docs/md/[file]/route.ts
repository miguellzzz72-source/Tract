import { plainText } from "@/lib/docs/content";
import { pages } from "@/lib/docs/nav";

export const dynamic = "force-static";
export const dynamicParams = false;
export const generateStaticParams = () => pages.map((p) => ({ file: `${p.file}.md` }));

export async function GET(_: Request, { params }: { params: Promise<{ file: string }> }) {
  const { file } = await params;
  const page = pages.find((p) => `${p.file}.md` === file);
  if (!page) return new Response("Página não encontrada", { status: 404 });
  return new Response(plainText(page), { headers: { "content-type": "text/markdown; charset=utf-8" } });
}
