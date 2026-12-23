import type { Poll, Results } from "./api";
import { percentById } from "./percent";

export type HiddenMajority = { text: string; actual: number; expected: number };

/** An answer most people chose while expecting to be in the minority. */
export function hiddenMajority(poll: Poll, results: Results): HiddenMajority | null {
  const shares = percentById(results);
  for (const option of results.options) {
    if (option.expected === null || option.votes * 2 <= results.total || option.expected >= 50) continue;
    const text = poll.options.find((o) => o.id === option.id)?.text;
    if (text) return { text, actual: shares.get(option.id) ?? 0, expected: Math.round(option.expected) };
  }
  return null;
}
