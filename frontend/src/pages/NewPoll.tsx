import { useRef, useState, type FormEvent } from "react";
import { useNavigate } from "react-router";
import { api, messageOf } from "../lib/api";

const MAX_OPTIONS = 6;
const TIMES = [
  { label: "When I close it", minutes: 0 },
  { label: "5 minutes", minutes: 5 },
  { label: "15 minutes", minutes: 15 },
  { label: "1 hour", minutes: 60 },
  { label: "1 day", minutes: 1440 },
  { label: "1 week", minutes: 10080 },
];

export function NewPoll() {
  const navigate = useNavigate();
  const nextId = useRef(2);
  const [question, setQuestion] = useState("");
  const [options, setOptions] = useState([
    { id: 0, text: "" },
    { id: 1, text: "" },
  ]);
  const [minutes, setMinutes] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const poll = await api.createPoll({
        question,
        options: options.map((o) => o.text),
        closesAt: minutes ? new Date(Date.now() + minutes * 60_000).toISOString() : null,
      });
      await navigate(`/p/${poll.slug}/results`);
    } catch (e) {
      setError(messageOf(e));
      setBusy(false);
    }
  }

  return (
    <section className="page narrow">
      <title>New poll | Trustflo</title>
      <h1>What do you want to ask?</h1>
      <p>Questions people hesitate to answer out loud work best.</p>
      <form onSubmit={submit} className="form">
        <label>
          Question
          <textarea
            value={question}
            onChange={(e) => setQuestion(e.target.value)}
            required
            maxLength={200}
            rows={3}
            placeholder="Is this course moving too fast for you?"
          />
        </label>
        <fieldset>
          <legend>Answers</legend>
          {options.map((option, i) => (
            <div className="option-field" key={option.id}>
              <input
                aria-label={`Answer ${i + 1}`}
                value={option.text}
                required
                maxLength={80}
                onChange={(e) =>
                  setOptions(options.map((o) => (o.id === option.id ? { ...o, text: e.target.value } : o)))
                }
              />
              {options.length > 2 && (
                <button
                  type="button"
                  className="link"
                  aria-label={`Remove answer ${i + 1}`}
                  onClick={() => setOptions(options.filter((o) => o.id !== option.id))}
                >
                  Remove
                </button>
              )}
            </div>
          ))}
          {options.length < MAX_OPTIONS && (
            <button
              type="button"
              className="link"
              onClick={() => setOptions([...options, { id: nextId.current++, text: "" }])}
            >
              Add an answer
            </button>
          )}
        </fieldset>
        <label>
          Close voting
          <select value={minutes} onChange={(e) => setMinutes(Number(e.target.value))}>
            {TIMES.map((t) => (
              <option key={t.minutes} value={t.minutes}>
                {t.minutes ? `After ${t.label}` : t.label}
              </option>
            ))}
          </select>
        </label>
        {error && (
          <p role="alert" className="error">
            {error}
          </p>
        )}
        <button className="button" disabled={busy}>
          {busy ? "Creating…" : "Create poll"}
        </button>
      </form>
    </section>
  );
}
