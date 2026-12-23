import { useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { Notice } from "../components/Notice";
import { ResultList } from "../components/ResultList";
import { Share } from "../components/Share";
import { api, messageOf } from "../lib/api";
import { hiddenMajority } from "../lib/insight";
import { people } from "../lib/percent";
import { useLivePoll, type LiveStatus } from "../lib/useLivePoll";

const STATUS: Record<LiveStatus, string> = {
  connecting: "Connecting…",
  live: "Live",
  reconnecting: "Connection lost. Reconnecting…",
};

/** Repeats a value at most every few seconds, so screen readers aren't flooded. */
function useCalm(value: string) {
  const latest = useRef(value);
  const [calm, setCalm] = useState(value);
  useEffect(() => {
    latest.current = value;
  }, [value]);
  useEffect(() => {
    const timer = window.setInterval(() => setCalm(latest.current), 5000);
    return () => window.clearInterval(timer);
  }, []);
  return calm;
}

export function ResultsPage() {
  const { slug = "" } = useParams();
  return <LiveResults key={slug} slug={slug} />;
}

function LiveResults({ slug }: { slug: string }) {
  const navigate = useNavigate();
  const { page, error, status, reload } = useLivePoll(slug);
  const [problem, setProblem] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const announcement = useCalm(page ? `${people(page.results.total)} voted` : "");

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

  const { poll, results, mine } = page;
  const insight = hiddenMajority(poll, results);

  async function run(action: () => Promise<unknown>) {
    setProblem(null);
    try {
      await action();
    } catch (e) {
      setProblem(messageOf(e));
    }
  }

  return (
    <section className="page results-page">
      <title>{`${poll.question} | Trustflo`}</title>
      {poll.demo && <p className="demo-note">Demo room. The other voters are simulated.</p>}
      <h1>{poll.question}</h1>
      <p className="status-line">
        <span className={`status ${poll.closed ? "closed" : status}`}>
          {poll.closed ? "Voting closed" : STATUS[status]}
        </span>
        <span>{results.total === 0 ? "No votes yet" : `${people(results.total)} voted`}</span>
      </p>
      <output className="sr-only">{announcement}</output>

      {insight && (
        <p className="insight">
          {insight.actual}% chose &ldquo;{insight.text}&rdquo;. They thought only {insight.expected}% would.
        </p>
      )}
      <ResultList poll={poll} results={results} />
      {results.total > 0 && <p className="note">Each group of 100 figures stands for everyone who voted.</p>}

      {!poll.closed && <Share slug={poll.slug} />}
      <div className="actions">
        {!poll.closed && !page.vote?.done && (
          <Link className="button" to={`/p/${poll.slug}`}>
            {page.vote ? "Finish your guess" : "Vote in this poll"}
          </Link>
        )}
        {mine && !poll.closed && (
          <button type="button" className="button quiet" onClick={() => run(() => api.closePoll(slug))}>
            Close voting
          </button>
        )}
        {mine &&
          (confirming ? (
            <span className="confirm">
              Delete this poll and its votes?
              <button
                type="button"
                className="button danger"
                onClick={() => run(async () => (await api.deletePoll(slug), navigate("/polls")))}
              >
                Delete poll
              </button>
              <button type="button" className="link" onClick={() => setConfirming(false)}>
                Keep it
              </button>
            </span>
          ) : (
            <button type="button" className="link" onClick={() => setConfirming(true)}>
              Delete poll
            </button>
          ))}
      </div>
      {problem && (
        <p role="alert" className="error">
          {problem}
        </p>
      )}
    </section>
  );
}
