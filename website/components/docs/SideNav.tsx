import { NavLink } from "@/components/nav/NavLink";
import { groups, hrefOf } from "@/lib/docs/nav";
import { Icon } from "./Icon";
import styles from "./SideNav.module.css";

export function SideNav({ onClick }: { onClick?: () => void }) {
  return groups.map((g) => (
    <div key={g.name} className={styles.group}>
      <h2>{g.name}</h2>
      <ul>
        {g.pages.map((p) => (
          <li key={p.slug}>
            <NavLink href={hrefOf(p.slug)} onClick={onClick}>
              <Icon name={p.icon} />
              {p.name}
            </NavLink>
          </li>
        ))}
      </ul>
    </div>
  ));
}
