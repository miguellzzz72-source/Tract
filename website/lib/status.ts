/** What the robot of deploy/acordado.js answers: the last visit, and for each day how many were answered and made. */
export type Measured = { agora: { no_ar: boolean; ms: number; em: string }; dias: Record<string, [number, number]> };

export const DAYS = 90;
/** Three visits in a row without an answer from the robot means it is the one that stopped. */
const STALE_MS = 20 * 60_000;

export type Day = { day: string; good: number; all: number };

/** The last 90 days, the oldest first. A day before the measuring began has no visits. */
export function days(measured: Measured, now: Date): Day[] {
  return Array.from({ length: DAYS }, (_, i) => {
    const day = new Date(now.getTime() - (DAYS - 1 - i) * 86_400_000).toISOString().slice(0, 10);
    const [good, all] = measured.dias[day] ?? [0, 0];
    return { day, good, all };
  });
}

export const isStale = (measured: Measured, now: Date) => now.getTime() - new Date(measured.agora.em).getTime() > STALE_MS;

/** Rounded down, so that one failure never reads as 100%. */
export function share(good: number, all: number) {
  const tenths = Math.floor((good / all) * 1000) / 10;
  return `${tenths.toLocaleString("pt-BR", { maximumFractionDigits: 1 })}%`;
}
