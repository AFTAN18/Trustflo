import type { Poll, Results } from "../lib/api";
import { people, percentById } from "../lib/percent";
import { Crowd } from "./Crowd";

export function ResultList({ poll, results }: { poll: Poll; results: Results }) {
  const shares = percentById(results);
  const most = Math.max(1, ...results.options.map((o) => o.votes));
  const byId = new Map(results.options.map((o) => [o.id, o]));
  return (
    <ul className="results">
      {poll.options.map((option) => {
        const result = byId.get(option.id);
        const percent = shares.get(option.id) ?? 0;
        const votes = result?.votes ?? 0;
        const expected = result?.expected == null ? null : Math.round(result.expected);
        return (
          <li key={option.id}>
            <div className="result-head">
              <h2>{option.text}</h2>
              <p className="result-number">
                {percent}% <small>{people(votes)}</small>
              </p>
            </div>
            <Crowd percent={percent} marker={expected} strong={votes === most} />
            {expected !== null && (
              <p className="expected">People who chose this expected {expected}% to agree.</p>
            )}
          </li>
        );
      })}
    </ul>
  );
}
