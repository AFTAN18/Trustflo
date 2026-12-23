import type { Poll, Results } from "./api";
import { percentById } from "./percent";

export type Insight = { kind: "majority" | "minority"; text: string; actual: number; expected: number };

/**
 * The biggest surprise in the room, if there is one: a majority that expected to
 * be a minority, or a minority that expected to be the majority.
 */
export function findInsight(poll: Poll, results: Results): Insight | null {
  const shares = percentById(results);
  let best: Insight | null = null;
  for (const { id, votes, expected } of results.options) {
    const text = poll.options.find((o) => o.id === id)?.text;
    if (expected === null || !text) continue;
    const majority = votes * 2 > results.total && expected < 50;
    const minority = votes * 2 < results.total && expected > 50;
    if (!majority && !minority) continue;
    const found: Insight = {
      kind: majority ? "majority" : "minority",
      text,
      actual: shares.get(id) ?? 0,
      expected: Math.round(expected),
    };
    const gap = (i: Insight) => Math.abs(i.actual - i.expected);
    if (!best || gap(found) > gap(best)) best = found;
  }
  return best;
}
