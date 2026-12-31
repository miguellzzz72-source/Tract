import { Hero } from "@/components/hero/Hero";
import { Capabilities } from "@/components/home/Capabilities";
import { Developers } from "@/components/home/Developers";
import { FinalCta } from "@/components/home/FinalCta";
import { Integrations } from "@/components/home/Integrations";
import { Paths } from "@/components/home/Paths";
import { Problem } from "@/components/home/Problem";
import { Story } from "@/components/story/Story";
import { pageMeta } from "@/lib/metadata";
import { site } from "@/site.config";

export const metadata = pageMeta({ description: site.description, path: "/en/" });

export default function Home() {
  return (
    <>
      <Hero />
      <Problem />
      <Story />
      <Capabilities />
      <Developers />
      <Integrations />
      <Paths />
      <FinalCta />
    </>
  );
}
