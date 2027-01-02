import { docsHome } from "@/lib/docs/nav";
import { appUrl, examplesHref, mailto, pilotHref, pricingHref, repoFile, signInHref, signUpHref, site, startHref, tryHref } from "@/site.config";

/** Portuguese is for whoever runs a business. English is for whoever reads the code. */
export type Locale = "pt" | "en";

type Link = { label: string; href: string; within?: boolean };

type ShellText = {
  lang: string;
  home: string;
  homeLabel: string;
  title: string;
  description: string;
  skip: string;
  nav: Link[];
  navLabel: string;
  /** The same site for the other audience. */
  other: Link & { lang: string };
  signIn: Link;
  action: Link;
  menu: { name: string; open: string; close: string; note: string };
  footerLabel: string;
  footer: { title: string; links: Link[] }[];
  legal: string;
  motion: string;
};

const email = { label: site.email, href: mailto("Tract") };

const pt: Link[] = [
  { label: "Como funciona", href: "/#como-funciona" },
  { label: "Assistentes", href: "/#assistentes" },
  { label: "Segurança", href: "/#seguranca" },
  { label: "Preços", href: "/precos/" },
  { label: "Desenvolvedores", href: docsHome, within: true },
];

const en: Link[] = [
  { label: "Product", href: "/en/#product" },
  { label: "How it works", href: "/en/#how-it-works" },
  { label: "Developers", href: "/en/#developers" },
  { label: "Try it", href: tryHref },
  { label: "Pricing", href: pricingHref },
];

export const shell: Record<Locale, ShellText> = {
  pt: {
    lang: "pt-BR",
    home: "/",
    homeLabel: "Tract, página inicial",
    title: "Tract: confira se o dinheiro das vendas caiu na conta",
    description:
      "Envie o extrato do banco e a planilha de vendas. O Tract compara linha por linha e mostra a venda que não caiu, a tarifa a mais e o valor que ninguém explicou.",
    skip: "Ir para o conteúdo",
    nav: pt,
    navLabel: "Principal",
    other: { label: "English", href: "/en/", lang: "en" },
    signIn: { label: "Entrar", href: signInHref },
    action: { label: "Criar conta", href: signUpHref },
    menu: { name: "Menu", open: "Abrir menu", close: "Fechar menu", note: "Sem cartão. Grátis até 300 linhas de extrato por mês." },
    footerLabel: "Rodapé",
    footer: [
      { title: "Tract", links: [...pt.filter((l) => l.href !== docsHome), { label: "O que ele acha", href: "/#o-que-acha" }, { label: "Privacidade", href: "/privacidade/" }, { label: "Está no ar?", href: "/status/" }] },
      { title: "Sua conta", links: [{ label: "Entrar", href: signInHref }, { label: "Criar conta", href: signUpHref }, email] },
      {
        title: "Para desenvolvedores",
        links: [
          { label: "Documentação", href: docsHome },
          { label: "Artigos", href: "/artigos/" },
          { label: "Exemplos prontos", href: examplesHref },
          { label: "English", href: "/en/" },
          { label: "Código no GitHub", href: site.repo },
          { label: "Licença", href: repoFile("LICENSE.md") },
        ],
      },
    ],
    legal: "O Tract lê e compara. Ele não movimenta nem guarda dinheiro.",
    motion: "Animações",
  },
  en: {
    lang: "en",
    home: "/en/",
    homeLabel: "Tract home",
    title: site.title,
    description: site.description,
    skip: "Skip to content",
    nav: en,
    navLabel: "Main",
    other: { label: "Português", href: "/", lang: "pt-BR" },
    signIn: { label: "Get started", href: startHref },
    action: { label: "Run a pilot", href: pilotHref },
    menu: {
      name: "Menu",
      open: "Open menu",
      close: "Close menu",
      note: "Free for development, testing and evaluation. Production use needs a commercial licence.",
    },
    footerLabel: "Footer",
    footer: [
      {
        title: "Site",
        links: [
          ...en,
          { label: "Run a pilot", href: pilotHref },
          { label: "Get started", href: startHref },
          { label: "Articles", href: "/en/articles/" },
          { label: "Português", href: "/" },
        ],
      },
      {
        title: "Source",
        links: [
          { label: "GitHub", href: site.repo },
          { label: "Examples", href: examplesHref },
          { label: "API contract", href: repoFile("openapi/tract.yaml") },
          { label: "Licence", href: repoFile("LICENSE.md") },
        ],
      },
      { title: "Contact", links: [{ label: "Hosted app", href: appUrl }, email] },
    ],
    legal:
      "Source-available under the Business Source License 1.1. Free for development, testing and evaluation. Production use needs a commercial licence. Converts to Apache 2.0 on 7 December 2030.",
    motion: "Animations",
  },
};
