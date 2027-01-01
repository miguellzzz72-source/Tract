import type { Endpoint, Field } from "@/lib/docs/reference";
import { Anchor } from "./Body";
import styles from "./Endpoints.module.css";

function Fields({ name, fields }: { name: string; fields: Field[] }) {
  if (fields.length === 0) return null;
  return (
    <div className={styles.fields}>
      <h4>{name}</h4>
      <dl>
        {fields.map((f) => (
          <div key={f.name}>
            <dt>
              <code>{f.name}</code>
            </dt>
            <dd>
              {f.type}
              {f.required && <b>, obrigatório</b>}
              {f.values && <span className={styles.values}>{f.values.join(", ")}</span>}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

/** Every call of a group, one line each. What it takes opens under it. */
export function Endpoints({ endpoints }: { endpoints: Endpoint[] }) {
  const groups = Map.groupBy(endpoints, (e) => e.group);
  return [...groups].map(([name, list]) => (
    <section key={name} className={styles.group}>
      <h2 id={list[0]?.groupId}>
        <Anchor id={list[0]?.groupId ?? ""}>{name}</Anchor>
      </h2>
      {list.map((e) => (
        <details key={e.id} id={e.id} className={styles.call}>
          <summary>
            <span className={styles.method} data-write={e.method !== "GET" || undefined}>
              {e.method}
            </span>
            <span className={styles.what}>
              <code>{e.path}</code>
              <span>{e.says}</span>
            </span>
          </summary>
          <div className={styles.inside}>
            <p>
              Nas bibliotecas: <code>{e.library}</code>
            </p>
            <Fields name="Na consulta" fields={e.query} />
            <Fields name="No corpo" fields={e.body} />
          </div>
        </details>
      ))}
    </section>
  ));
}
