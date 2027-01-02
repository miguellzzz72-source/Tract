import type { Locale } from "@/lib/shell";

export const words = {
  pt: {
    title: "O que aprendemos conferindo dinheiro",
    lead: "Problemas reais de quem move e confere dinheiro, com as medições e o código. Também os nossos erros.",
    minutes: (n: number) => `${n} min de leitura`,
    other: "Read in English",
    more: "Outro artigo",
    end: "O Tract confere o que o seu sistema diz com o que o banco diz, linha por linha.",
  },
  en: {
    title: "What we learned from checking money",
    lead: "Real problems of moving and reconciling money, with the measurements and the code. Our own mistakes included.",
    minutes: (n: number) => `${n} min read`,
    other: "Ler em português",
    more: "Another article",
    end: "Tract checks what your system says against what the bank says, line by line.",
  },
} satisfies Record<Locale, unknown>;

export const dayOf = (date: string, locale: Locale) =>
  new Intl.DateTimeFormat(locale === "pt" ? "pt-BR" : "en-GB", { dateStyle: "long", timeZone: "UTC" }).format(new Date(date));
