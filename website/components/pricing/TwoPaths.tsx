import { Enter } from "@/components/motion/Enter";
import { Button } from "@/components/ui/Button";
import { order } from "@/lib/order";
import { mailto, startHref } from "@/site.config";
import styles from "./TwoPaths.module.css";

const selfHosted = [
  "Read, change and redistribute the code",
  "Run it for development, testing and evaluation",
  "Use it in production up to 300 statement lines and 300 ledger transactions a month",
  "Becomes Apache 2.0 on 7 December 2030",
];

const commercial = [
  "The right to run Tract in production above the free limit",
  "Plans by monthly statement lines, or a custom volume",
  "Arranged by email today. There is no online signup",
];

/** The two ways to use Tract, as the two sides of the mark. Shared by the home and pricing pages. */
export function TwoPaths({ heading: Heading = "h3" }: { heading?: "h2" | "h3" }) {
  return (
    <Enter className={styles.paths}>
      <div className={styles.path} data-ground="paper" data-move="left">
        <Heading className={styles.name}>Self-hosted</Heading>
        <p className={styles.sub}>Source-available, no charge</p>
        <ul>
          {selfHosted.map((t) => (
            <li key={t}>{t}</li>
          ))}
        </ul>
        <p className={styles.limit}>Above the free limit, or offered as a service, it needs a commercial licence.</p>
        <Button href={startHref}>Run it locally</Button>
      </div>
      <div className={styles.path} data-ground="carbon" data-move="right" style={order(0, 90)}>
        <Heading className={styles.name}>Commercial</Heading>
        <p className={styles.sub}>From R$497 a month</p>
        <ul>
          {commercial.map((t) => (
            <li key={t}>{t}</li>
          ))}
        </ul>
        <p className={styles.limit}>You still run it on your own infrastructure.</p>
        <Button href={mailto("Commercial licence for Tract")} variant="outline">
          Ask for a licence
        </Button>
      </div>
    </Enter>
  );
}
