/** Where the 100 people in the hero stand, and when each one reacts. */

export const PEOPLE = 100;
export const AGREE = 78;
const COLUMNS = 10;
const YOU = 44;

export type Person = {
  you: boolean;
  /** Position in the loose crowd, from 0 to 1. */
  loose: { x: number; y: number };
  /** Position in the tidy block, from 0 to 1, filled from the bottom left. */
  seat: { x: number; y: number };
  /** Which way they face while the lights are off. 0 is straight away from you. */
  away: number;
  /** Place in the final count. Under AGREE means this person agrees. */
  rank: number;
};

/** Small repeatable random numbers, so the crowd looks the same on every visit. */
function random(seed: number) {
  let state = seed;
  return () => {
    state = (state * 1664525 + 1013904223) >>> 0;
    return state / 2 ** 32;
  };
}

export function buildRoom(): Person[] {
  const next = random(11);
  const loose = Array.from({ length: PEOPLE }, (_, i) => {
    const row = Math.floor(i / COLUMNS);
    const shift = row % 2 ? 0.25 : -0.25;
    return {
      x: ((i % COLUMNS) + 0.5 + shift + (next() - 0.5) * 0.5) / COLUMNS,
      y: (row + 0.5 + (next() - 0.5) * 0.55) / COLUMNS,
    };
  });

  // Agreement spreads outward from you, with a few holdouts mixed in.
  const you = loose[YOU]!;
  const order = loose
    .map((p, i) => ({
      i,
      reach: i === YOU ? -1 : Math.hypot(p.x - you.x, p.y - you.y) + (next() < 0.2 ? 1 : 0),
    }))
    .sort((a, b) => a.reach - b.reach);
  const rank = new Map(order.map(({ i }, position) => [i, position]));

  return loose.map((p, i) => {
    const r = rank.get(i)!;
    return {
      you: i === YOU,
      loose: p,
      seat: seatAt(r),
      away: (next() - 0.5) * 1.6,
      rank: r,
    };
  });
}

export function seatAt(rank: number) {
  return {
    x: ((rank % COLUMNS) + 0.5) / COLUMNS,
    y: 1 - (Math.floor(rank / COLUMNS) + 0.5) / COLUMNS,
  };
}

/** The outline around the first `count` seats, as points from 0 to 1. */
export function outline(count: number): [number, number][] {
  const n = Math.max(0, Math.min(PEOPLE, Math.round(count)));
  const full = Math.floor(n / COLUMNS);
  const extra = (n % COLUMNS) / COLUMNS;
  const top = 1 - full / COLUMNS;
  if (n === 0) return [];
  if (extra === 0) return [[0, 1], [0, top], [1, top], [1, 1]];
  const higher = top - 1 / COLUMNS;
  if (full === 0) return [[0, 1], [0, higher], [extra, higher], [extra, 1]];
  return [[0, 1], [0, higher], [extra, higher], [extra, top], [1, top], [1, 1]];
}
