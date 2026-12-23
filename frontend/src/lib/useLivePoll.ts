import { useCallback, useEffect, useState } from "react";
import { api, ApiError, liveUrl, messageOf, type PollPage, type Results, type Vote } from "./api";

type Message = { type: "results"; closed: boolean; results: Results } | { type: "deleted" };
export type LiveStatus = "connecting" | "live" | "reconnecting";

const HEARTBEAT_MS = 25_000;
const MAX_WAIT_MS = 15_000;

/** Ignores an update that is older than what is already on screen. */
export function applyResults(page: PollPage, results: Results, closed: boolean): PollPage {
  const newest = results.version >= page.results.version ? results : page.results;
  return { ...page, results: newest, poll: { ...page.poll, closed: page.poll.closed || closed } };
}

/** Loads a poll, then keeps its results up to date over a WebSocket. Use a new component per slug. */
export function useLivePoll(slug: string) {
  const [page, setPage] = useState<PollPage | null>(null);
  const [error, setError] = useState<{ message: string; missing: boolean } | null>(null);
  const [status, setStatus] = useState<LiveStatus>("connecting");

  const load = useCallback(() => {
    api.poll(slug).then(setPage, (e) =>
      setError({ message: messageOf(e), missing: e instanceof ApiError && e.status === 404 }),
    );
  }, [slug]);
  useEffect(load, [load]);

  const ready = page !== null;
  useEffect(() => {
    if (!ready) return;
    let socket: WebSocket | undefined;
    let heartbeat: number | undefined;
    let retry: number | undefined;
    let failures = 0;
    let stopped = false;

    const connect = () => {
      window.clearTimeout(retry);
      const ws = new WebSocket(liveUrl(slug));
      socket = ws;
      ws.onopen = () => {
        heartbeat = window.setInterval(() => ws.send("ping"), HEARTBEAT_MS);
      };
      ws.onmessage = (event) => {
        failures = 0;
        setStatus("live");
        const message = JSON.parse(event.data as string) as Message;
        if (message.type === "deleted") {
          stopped = true;
          ws.close();
          setError({ message: "This poll was deleted by the person who made it.", missing: true });
          return;
        }
        setPage((p) => p && applyResults(p, message.results, message.closed));
      };
      ws.onclose = () => {
        window.clearInterval(heartbeat);
        if (stopped) return;
        setStatus("reconnecting");
        // The random part stops a whole room reconnecting at the same instant.
        const wait = Math.min(MAX_WAIT_MS, 1000 * 2 ** failures) * (0.5 + Math.random() / 2);
        failures += 1;
        retry = window.setTimeout(connect, wait);
      };
    };

    const wake = () => {
      if (document.visibilityState === "visible" && socket?.readyState === WebSocket.CLOSED && !stopped) {
        failures = 0;
        connect();
      }
    };

    connect();
    document.addEventListener("visibilitychange", wake);
    window.addEventListener("online", wake);
    return () => {
      stopped = true;
      window.clearTimeout(retry);
      window.clearInterval(heartbeat);
      document.removeEventListener("visibilitychange", wake);
      window.removeEventListener("online", wake);
      socket?.close();
    };
  }, [slug, ready]);

  // A timed poll closes on its own, with no message from the server.
  const closesAt = page?.poll.closesAt;
  const closed = page?.poll.closed;
  useEffect(() => {
    if (!closesAt || closed) return;
    const timer = window.setInterval(() => {
      if (Date.now() >= Date.parse(closesAt)) {
        setPage((p) => p && { ...p, poll: { ...p.poll, closed: true } });
      }
    }, 1000);
    return () => window.clearInterval(timer);
  }, [closesAt, closed]);

  const setVote = useCallback((vote: Vote) => setPage((p) => p && { ...p, vote }), []);
  const reload = useCallback(() => {
    setError(null);
    load();
  }, [load]);
  return { page, error, status, setVote, reload };
}
