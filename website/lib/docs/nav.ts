/** The pages of the documentation, in reading order. A page is content/docs/<file>.md or a group of the reference. */
export type DocPage = { slug: string; file: string; name: string; icon: IconName };
export type DocGroup = { name: string; pages: DocPage[] };

/* The icons of the app (console/src/ui/Icon.jsx), on the same grid of 20 with the same line. */
export const icons = {
  inicio: "M10 2.8 11.9 8.1 17.2 10l-5.3 1.9L10 17.2l-1.9-5.3L2.8 10l5.3-1.9z",
  chaves: "M3.5 13a3.5 3.5 0 1 0 7 0 3.5 3.5 0 1 0-7 0M9.5 10.5l7-7M13.5 6.5l2.5 2.5",
  bibliotecas: "M7 5.5 2.8 10 7 14.5M13 5.5l4.2 4.5-4.2 4.5",
  servidor: "M3.5 3.5h13v5.5h-13zM3.5 11h13v5.5h-13zM6.3 6.2h1.4M6.3 13.8h1.4",
  conferir: "M3.5 3.5h8v10h-8zM11.5 6.5h5v10h-8v-3",
  resultado: "M5 17V3.5h10.5L13 7l2.5 3.5H5",
  provedores: "M7 3v4M13 3v4M5 7h10v3a5 5 0 0 1-10 0zM10 15v3",
  livro: "M4 15V5a1.5 1.5 0 0 1 1.5-1.5H16v13H5.5a1.5 1.5 0 0 1 0-3H16M7.5 7H13",
  transacoes: "M3 7h13l-3-3M17 13H4l3 3",
  lotes: "M3.5 7 10 3.5 16.5 7 10 10.5zM3.5 10.5 10 14l6.5-3.5M3.5 13.8 10 17.2l6.5-3.4",
  avisos: "M10 3.5a4.5 4.5 0 0 1 4.5 4.5v4l2 2.5h-13l2-2.5V8A4.5 4.5 0 0 1 10 3.5M8 17h4",
  assistentes: "M3.5 4h13v9.5H10L6.5 17v-3.5h-3zM7 7.5h6M7 10h4",
  erros: "M10 3.2 17.5 16.5h-15zM10 8v4M10 14v.6",
  api: "M7.5 3.5H6a2 2 0 0 0-2 2v2.7L2.5 10 4 11.8v2.7a2 2 0 0 0 2 2h1.5M12.5 3.5H14a2 2 0 0 1 2 2v2.7l1.5 1.8-1.5 1.8v2.7a2 2 0 0 1-2 2h-1.5",
  buscar: "M3.5 8.5a5 5 0 1 0 10 0 5 5 0 1 0-10 0M12.2 12.2l4.3 4.3",
  copiar: "M7 7h9.5v9.5H7zM13 7V3.5H3.5V13H7",
} as const;
export type IconName = keyof typeof icons;

const page = (slug: string, name: string, icon: IconName = slug as IconName): DocPage => ({ slug, file: slug || "inicio", name, icon });

export const groups: DocGroup[] = [
  {
    name: "Comece aqui",
    pages: [page("", "Primeiros passos", "inicio"), page("bibliotecas", "Bibliotecas"), page("chaves", "Chaves e permissões"), page("exemplos", "Exemplos prontos", "lotes"), page("servidor-proprio", "No seu servidor", "servidor")],
  },
  {
    name: "Conferência",
    pages: [page("conferir", "Conferir um extrato"), page("resultado", "Ler o que não bateu"), page("provedores", "Ligar um meio de pagamento"), page("outra-api", "Ligar qualquer API", "buscar")],
  },
  {
    name: "Livro",
    pages: [page("livro", "Como o livro funciona"), page("transacoes", "Registrar transações"), page("lotes", "Enviar em lote")],
  },
  {
    name: "Integração",
    pages: [page("avisos", "Receber avisos"), page("assistentes", "Claude e ChatGPT"), page("erros", "Erros e novas tentativas")],
  },
  {
    name: "Referência",
    pages: [page("api-livro", "Livro", "api"), page("api-conferencia", "Conferência", "api"), page("api-avisos", "Avisos", "api")],
  },
];

export const pages = groups.flatMap((g) => g.pages.map((p) => ({ ...p, group: g.name })));
export const docsHome = "/docs/";
export const hrefOf = (slug: string) => (slug ? `${docsHome}${slug}/` : docsHome);
/** The same page as plain text, for an assistant or a copy. */
export const textOf = (p: DocPage) => `${docsHome}md/${p.file}.md`;
