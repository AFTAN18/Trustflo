import { useState } from "react";
import { useNavigate } from "react-router";
import { api, messageOf } from "../lib/api";

export function DemoButton({ className = "button" }: { className?: string }) {
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function open() {
    setBusy(true);
    setError(null);
    try {
      const poll = await api.demo();
      await navigate(`/p/${poll.slug}`);
    } catch (e) {
      setError(messageOf(e));
      setBusy(false);
    }
  }

  return (
    <>
      <button type="button" className={className} onClick={open} disabled={busy}>
        {busy ? "Opening the room…" : "Try a live room"}
      </button>
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
    </>
  );
}
