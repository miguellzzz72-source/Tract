/** Every external link and shared route lives here. Do not hardcode them elsewhere. */
export const site = {
  name: "Tract",
  /**
   * Replace when the final domain exists: canonical links, the Open Graph image, robots.txt
   * and sitemap.xml are all built from it, and public/llms.txt names it. No trailing slash.
   */
  url: "https://tractledger.pages.dev",
  title: "Tract: reconciliation on a double-entry ledger",
  description:
    "Tract matches provider statements against a double-entry ledger, shows the evidence behind each pair, isolates what does not reconcile, and closes the day with an immutable record.",
  repo: "https://github.com/miguellzzz72-source/Tract",
  email: "j4633705@gmail.com",
} as const;

/** The hosted app. It serves the console, sign-in and sign-up. */
export const appUrl = "https://tractledger.onrender.com/app/";
/**
 * The hosted app is a test version on a free host, and the pages say so.
 * Turn it off together with TRACT_CONSOLE_PREVIEW, when the app moves to a paid host.
 */
export const preview: boolean = true;
/**
 * Whether the hosted app takes money: it does once TRACT_BILLING_PIX_KEY, _NAME and _CITY are
 * set there. public/llms.txt says the same by hand.
 */
export const selling: boolean = true;
/** What deploy/acordado.js writes down every five minutes. */
export const statusUrl = "https://tract-acordado.j4633705.workers.dev/";
export const signInHref = `${appUrl}#/`;
export const signUpHref = `${appUrl}#/criar-conta`;

/** The way to pay. Without an account it asks for one first, and then goes on. */
export const buyHref = (plan: string) => `${appUrl}#/assinar?plano=${plan}`;

export const startHref = "/start/";
export const pricingHref = "/pricing/";
export const tryHref = "/try/";
export const sampleHref = "/try/?sample";
export const pilotHref = "/pilot/";

/** Examples that run with one command. */
export const examplesHref = `${site.repo}/tree/main/examples`;

/** A file in the repository, on the main branch. */
export const repoFile = (path: string) => `${site.repo}/blob/main/${path}`;

/** A mail link with the subject already filled in. */
export const mailto = (subject: string) => `mailto:${site.email}?subject=${encodeURIComponent(subject)}`;
