import { readFileSync } from "node:fs";
import path from "node:path";
import { parse } from "yaml";
import { says } from "./says";

/**
 * The reference is read from ../openapi/tract.yaml, which a test of the server keeps equal to
 * its routes, and from ../sdk/gen/operations.txt, which names each one in the libraries.
 * What is written by hand is only what each one does, in says.ts. An operation without a
 * sentence there is left out: it is for whoever runs the server, or it is not for an account.
 */
export type Field = { name: string; type: string; required: boolean; values?: string[] };
export type Endpoint = {
  id: string;
  method: string;
  path: string;
  says: string;
  library: string;
  group: string;
  groupId: string;
  first: boolean;
  query: Field[];
  body: Field[];
};

type Schema = { $ref?: string; type?: string; enum?: string[]; items?: Schema; properties?: Record<string, Schema>; required?: string[]; format?: string };
type Parameter = { $ref?: string; name?: string; in?: string; required?: boolean; schema?: Schema };
type Operation = { operationId?: string; parameters?: Parameter[]; requestBody?: { content?: Record<string, { schema?: Schema }> } };
type Contract = { paths: Record<string, Record<string, Operation>>; components: Record<string, Record<string, unknown>> };

const root = path.join(process.cwd(), "..");
const contract = parse(readFileSync(path.join(root, "openapi/tract.yaml"), "utf8")) as Contract;

const names = new Map<string, string>();
for (const line of readFileSync(path.join(root, "sdk/gen/operations.txt"), "utf8").split("\n")) {
  const [group, method, id] = line.trim().split(/\s+/);
  if (group && method && id && !group.startsWith("#") && !group.startsWith("-")) names.set(id, `${group}.${method}`);
}

const pages: Record<string, { name: string; groups: string[] }[]> = {
  "api-livro": [
    { name: "Transações", groups: ["transactions"] },
    { name: "Saldos", groups: ["balances"] },
    { name: "Livros", groups: ["ledgers"] },
    { name: "Pessoas", groups: ["identities"] },
  ],
  "api-conferencia": [
    { name: "Fontes", groups: ["sources"] },
    { name: "Extratos e vendas", groups: ["statements", "book"] },
    { name: "Conferências", groups: ["runs", "pairs"] },
    { name: "Achados", groups: ["findings"] },
    { name: "Fechamentos", groups: ["closes"] },
    { name: "Pagamentos", groups: ["payments"] },
  ],
  "api-avisos": [{ name: "Endereços e envios", groups: ["webhookEndpoints"] }],
};

export const isReference = (slug: string) => slug in pages;

function resolve<T extends { $ref?: string }>(value: T | undefined): T | undefined {
  if (!value?.$ref) return value;
  const [, , kind = "", name = ""] = value.$ref.split("/");
  return contract.components[kind]?.[name] as T | undefined;
}

const types: Record<string, string> = { string: "texto", integer: "inteiro", number: "número", boolean: "sim ou não", object: "objeto", array: "lista" };
function typeOf(schema: Schema | undefined): string {
  const s = resolve(schema);
  if (s?.format === "binary") return "arquivo";
  if (s?.format === "date-time") return "data e hora";
  return types[s?.type ?? ""] ?? "objeto";
}

const field = (name: string, schema: Schema | undefined, required: boolean): Field => ({ name, type: typeOf(schema), required, values: resolve(schema)?.enum });

function bodyOf(op: Operation): Field[] {
  const schema = resolve(Object.values(op.requestBody?.content ?? {})[0]?.schema);
  return Object.entries(schema?.properties ?? {})
    .map(([name, s]) => field(name, s, schema?.required?.includes(name) ?? false))
    .sort((a, b) => Number(b.required) - Number(a.required));
}

const all = Object.entries(contract.paths).flatMap(([route, methods]) =>
  Object.entries(methods).flatMap(([method, op]) => (op?.operationId ? [{ route, method: method.toUpperCase(), op, id: op.operationId }] : [])),
);
const order = ["GET", "POST", "PUT", "PATCH", "DELETE"];

export function reference(slug: string): Endpoint[] {
  return (pages[slug] ?? []).flatMap(({ name, groups }) =>
    all
      .filter(({ id }) => id in says && groups.includes(names.get(id)?.split(".")[0] ?? ""))
      .sort((a, b) => a.route.length - b.route.length || order.indexOf(a.method) - order.indexOf(b.method))
      .map(({ route, method, op, id }, i) => ({
        id,
        method,
        path: route,
        says: says[id] ?? "",
        library: names.get(id) ?? "",
        group: name,
        groupId: `grupo-${groups[0]}`,
        first: i === 0,
        query: (op.parameters ?? []).flatMap((p) => {
          const r = resolve(p);
          return r?.in === "query" && r.name ? [field(r.name, r.schema, r.required ?? false)] : [];
        }),
        body: bodyOf(op),
      })),
  );
}

export function referenceText(endpoints: Endpoint[]): string {
  const list = (title: string, fields: Field[]) =>
    fields.length ? `\n${title}: ${fields.map((f) => `\`${f.name}\` (${f.type}${f.required ? ", obrigatório" : ""}${f.values ? `: ${f.values.join(", ")}` : ""})`).join(", ")}` : "";
  return endpoints
    .map((e) => `${e.first ? `## ${e.group}\n\n` : ""}### ${e.method} ${e.path}\n\n${e.says} Nas bibliotecas: \`${e.library}\`.${list("Na consulta", e.query)}${list("No corpo", e.body)}`)
    .join("\n\n");
}
