import { useEffect, useRef, useState } from "react";
import { Link, useParams } from "react-router";
import { GuessSlider } from "../components/GuessSlider";
import { Notice } from "../components/Notice";
import { Reveal } from "../components/Reveal";
import { api, ApiError, messageOf } from "../lib/api";
import { useLivePoll } from "../lib/useLivePoll";

export function VotePage() {
  const { slug = "" } = useParams();
  return <Voting key={slug} slug={slug} />;
}

function Voting({ slug }: { slug: string }) {
  const { page, error, setVote, reload } = useLivePoll(slug);
  const [choice, setChoice] = useState<string | null>(null);
  const [guess, setGuess] = useState(50);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);

  // After voting or guessing, move focus to what appeared, so screen readers read it out.
  const next = useRef<HTMLDivElement & HTMLHeadingElement>(null);
  const [steps, setSteps] = useState(0);
  useEffect(() => {
    if (steps > 0) next.current?.focus();
  }, [steps]);

  if (error) {
    return (
      <Notice
        title={error.missing ? "This poll isn't available" : "We couldn't load this poll"}
        message={error.message}
        onRetry={error.missing ? undefined : reload}
      />
    );
  }
  if (!page) return <p className="loading">Loading…</p>;
  const { poll, results, vote } = page;

  async function send(action: () => Promise<Parameters<typeof setVote>[0]>) {
    setBusy(true);
    setProblem(null);
    try {
      setVote(await action());
      setSteps((n) => n + 1);
    } catch (e) {
      // Already voted, perhaps in another tab: carry on from that vote.
      if (e instanceof ApiError && e.vote) setVote(e.vote);
      else if (e instanceof ApiError && e.code === "already_guessed") reload();
      else setProblem(messageOf(e));
    } finally {
      setBusy(false);
    }
  }

  const problemText = problem && (
    <p role="alert" className="error">
      {problem}
    </p>
  );
  const resultsLink = (
    <Link className="button" to={`/p/${poll.slug}/results`}>
      See the whole room
    </Link>
  );

  let step;
  if (vote && (vote.done || poll.closed)) {
    step = (
      <>
        <Reveal poll={poll} results={results} vote={vote} focusRef={next} />
        {resultsLink}
      </>
    );
  } else if (poll.closed) {
    step = (
      <>
        <p>Voting has closed.</p>
        {resultsLink}
      </>
    );
  } else if (vote) {
    const answer = poll.options.find((o) => o.id === vote.optionId)?.text;
    step = (
      <form
        className="ballot"
        onSubmit={(e) => {
          e.preventDefault();
          void send(() => api.guess(slug, guess));
        }}
      >
        <h2 ref={next} tabIndex={-1}>
          What share of the room also said &ldquo;{answer}&rdquo;?
        </h2>
        <p>Your vote is in. Now take a guess before you see the results.</p>
        <GuessSlider value={guess} onChange={setGuess} label="Your guess" unit="%" disabled={busy} />
        {problemText}
        <div className="actions">
          <button className="button" disabled={busy}>
            Show me
          </button>
          <button
            type="button"
            className="link"
            disabled={busy}
            onClick={() => send(() => api.guess(slug, null))}
          >
            Skip the guess
          </button>
        </div>
      </form>
    );
  } else {
    step = (
      <form
        className="ballot"
        onSubmit={(e) => {
          e.preventDefault();
          if (choice) void send(() => api.vote(slug, choice));
        }}
      >
        <fieldset disabled={busy}>
          <legend className="sr-only">{poll.question}</legend>
          {poll.options.map((o) => (
            <label className="choice" key={o.id}>
              <input
                type="radio"
                name="option"
                value={o.id}
                checked={choice === o.id}
                onChange={() => setChoice(o.id)}
                required
              />
              <span>{o.text}</span>
            </label>
          ))}
        </fieldset>
        {problemText}
        <button className="button" disabled={busy}>
          Vote
        </button>
        <p className="note">Your name isn&rsquo;t asked for or stored. You can vote once and can&rsquo;t change it.</p>
      </form>
    );
  }

  return (
    <section className="page narrow">
      <title>{`${poll.question} | Trustflo`}</title>
      {poll.demo && <p className="demo-note">Demo room. The other voters are simulated.</p>}
      <h1 className="question">{poll.question}</h1>
      {step}
    </section>
  );
}
