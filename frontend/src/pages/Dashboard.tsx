import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router";
import { Notice } from "../components/Notice";
import { api, messageOf, type Poll } from "../lib/api";
import { people } from "../lib/percent";

type Row = Poll & { total: number };

export function Dashboard() {
  const [polls, setPolls] = useState<Row[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    api.polls().then(
      (r) => setPolls(r.polls),
      (e) => setError(messageOf(e)),
    );
  }, []);
  useEffect(load, [load]);

  if (error) {
    const retry = () => {
      setError(null);
      load();
    };
    return <Notice title="We couldn't load your polls" message={error} onRetry={retry} />;
  }
  if (!polls) return <p className="loading">Loading…</p>;

  return (
    <section className="page">
      <title>Your polls | Trustflo</title>
      <div className="title-row">
        <h1>Your polls</h1>
        {polls.length > 0 && (
          <Link className="button" to="/new">
            Create a poll
          </Link>
        )}
      </div>
      {polls.length === 0 ? (
        <div className="empty">
          <p>Nothing here yet. Ask your first question and share the link.</p>
          <Link className="button" to="/new">
            Create a poll
          </Link>
        </div>
      ) : (
        <ul className="poll-list">
          {polls.map((p) => (
            <li key={p.slug}>
              <Link to={`/p/${p.slug}/results`}>{p.question}</Link>
              <span>
                {p.total === 0 ? "No votes yet" : `${people(p.total)} voted`}
                {p.closed && ", closed"}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
