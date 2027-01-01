import { searchIndex } from "@/lib/docs/content";

export const dynamic = "force-static";

export const GET = () => Response.json(searchIndex());
