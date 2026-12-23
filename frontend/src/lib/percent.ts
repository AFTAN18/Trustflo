import type { Results } from "./api";

/**
 * Whole percentages that always add up to 100, by giving the leftover points to
 * the options that lost the most to rounding down.
 */
export function percentages(votes: number[]): number[] {
  const total = votes.reduce((sum, v) => sum + v, 0);
  if (total === 0) return votes.map(() => 0);
  const exact = votes.map((v) => (v * 100) / total);
  const whole = exact.map(Math.floor);
  const spare = 100 - whole.reduce((sum, v) => sum + v, 0);
  exact
    .map((value, i) => ({ i, lost: value - Math.floor(value) }))
    .sort((a, b) => b.lost - a.lost || a.i - b.i)
    .slice(0, spare)
    .forEach(({ i }) => (whole[i] = (whole[i] ?? 0) + 1));
  return whole;
}

export function percentById(results: Results): Map<string, number> {
  const shares = percentages(results.options.map((o) => o.votes));
  return new Map(results.options.map((o, i) => [o.id, shares[i] ?? 0]));
}

export const people = (n: number) => (n === 1 ? "1 person" : `${n} people`);
