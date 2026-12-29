import type { CSSProperties } from "react";
import styles from "./Wire.module.css";

/** A corner of a wire, in percent of the diagram's width and height. */
export type Point = readonly [x: number, y: number];

const turn = ([ax, ay]: Point, [bx, by]: Point) => (ax === bx ? (by > ay ? 90 : -90) : bx > ax ? 0 : 180);

type Props = { points: readonly Point[]; arrow?: boolean; strong?: boolean; hop?: number; current?: boolean };

/**
 * A right-angled line between two parts of a diagram. Each stretch is its own element placed in
 * percent, so the line keeps its weight and its arrowhead at every width, with no measuring.
 * `--draw` on a stretch runs from 0 to 1 and draws it from its starting end.
 */
export function Wire({ points, arrow = true, strong, hop, current }: Props) {
  const stretches = points.slice(1).map((to, i) => ({ from: points[i] ?? to, to }));
  const last = stretches[stretches.length - 1];
  return (
    <span className={styles.wire} data-strong={strong || undefined} data-hop={hop} data-current={current || undefined}>
      {stretches.map(({ from, to }, i) => {
        const across = from[1] === to[1];
        const back = across ? to[0] < from[0] : to[1] < from[1];
        const box = {
          "--x": Math.min(from[0], to[0]),
          "--y": Math.min(from[1], to[1]),
          "--size": Math.abs(across ? to[0] - from[0] : to[1] - from[1]),
        } as CSSProperties;
        return <i key={i} style={box} data-stretch data-across={across || undefined} data-back={back || undefined} />;
      })}
      {arrow && last && (
        <b
          data-head
          style={{ "--x": last.to[0], "--y": last.to[1], "--turn": `${turn(last.from, last.to)}deg` } as CSSProperties}
        />
      )}
    </span>
  );
}
