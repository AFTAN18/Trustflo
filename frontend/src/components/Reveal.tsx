import { animate, useReducedMotion } from "motion/react";
import { useEffect, useRef, useState, type Ref } from "react";
import type { Poll, Results, Vote } from "../lib/api";
import { people, percentById } from "../lib/percent";
import { Crowd } from "./Crowd";

function verdict(guess: number, actual: number) {
  const gap = actual - guess;
  if (Math.abs(gap) <= 5) return "You read the room well.";
  return gap > 0 ? "More people agree with you than you thought." : "Fewer people agree with you than you thought.";
}

type Props = { poll: Poll; results: Results; vote: Vote; focusRef?: Ref<HTMLDivElement> };

/** Shows how many people agree with you, counting up from your own guess. */
export function Reveal({ poll, results, vote, focusRef }: Props) {
  const still = useReducedMotion() ?? false;
  const actual = percentById(results).get(vote.optionId) ?? 0;
  const [counted, setCounted] = useState(vote.guess ?? 0);
  const from = useRef(counted);
  const shown = still ? actual : counted;
  const answer = poll.options.find((o) => o.id === vote.optionId)?.text;

  useEffect(() => {
    if (still) return;
    const run = animate(from.current, actual, {
      duration: 1.4,
      ease: [0.2, 0.8, 0.2, 1],
      onUpdate: (n) => {
        from.current = n;
        setCounted(Math.round(n));
      },
    });
    return () => run.stop();
  }, [actual, still]);

  return (
    <div className="reveal" ref={focusRef} tabIndex={-1}>
      <p className="reveal-lead">
        {vote.guess === null ? "People who agree with you" : `You guessed ${vote.guess}%. It's actually`}
      </p>
      <p className="reveal-number" aria-hidden="true">
        {shown}%
      </p>
      <p className="sr-only">{actual}%</p>
      <Crowd percent={shown} marker={vote.guess} strong />
      {vote.guess !== null && results.total > 1 && <h2>{verdict(vote.guess, actual)}</h2>}
      <p>
        You answered &ldquo;{answer}&rdquo;.{" "}
        {results.total === 1
          ? poll.closed
            ? "You were the only person to vote."
            : "You're the first to vote, so this will change."
          : `${people(results.total)} ${poll.closed ? "voted" : "have voted so far"}, including you.`}
      </p>
    </div>
  );
}
