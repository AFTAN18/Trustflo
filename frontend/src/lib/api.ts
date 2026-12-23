import { watchSlow } from "./slow";

export type Option = { id: string; text: string };

export type Poll = {
  slug: string;
  question: string;
  options: Option[];
  demo: boolean;
  closed: boolean;
  closesAt: string | null;
  createdAt: string;
};

export type OptionResult = {
  id: string;
  votes: number;
  guesses: number;
  /** Average guess from people who chose this option. Null until 5 have guessed. */
  expected: number | null;
};

export type Results = { version: number; total: number; options: OptionResult[] };
export type Vote = { optionId: string; guess: number | null; done: boolean };
export type PollPage = { poll: Poll; results: Results; vote: Vote | null; mine: boolean };
export type DemoRoom = "quiet" | "phone" | "learn";
export type User = { name: string; email: string };

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly vote?: Vote,
  ) {
    super(message);
  }
}

const request = <T>(method: string, path: string, body?: unknown) => watchSlow(send<T>(method, path, body));

async function send<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/api${path}`, {
      method,
      credentials: "same-origin",
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "offline", "Can't reach Trustflo. Check your connection and try again.");
  }
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => null);
  if (!res.ok || data === null) {
    throw new ApiError(
      res.status,
      data?.error?.code ?? "server_error",
      data?.error?.message ?? "The server isn't responding properly. Try again in a minute.",
      data?.vote,
    );
  }
  return data as T;
}

const at = (slug: string) => `/polls/${encodeURIComponent(slug)}`;

export const api = {
  me: () => request<{ user: User | null }>("GET", "/auth/me"),
  signup: (body: { name: string; email: string; password: string }) =>
    request<User>("POST", "/auth/signup", body),
  login: (body: { email: string; password: string }) => request<User>("POST", "/auth/login", body),
  logout: () => request<void>("POST", "/auth/logout"),

  polls: () => request<{ polls: (Poll & { total: number })[] }>("GET", "/polls"),
  createPoll: (body: { question: string; options: string[]; closesAt: string | null }) =>
    request<Poll>("POST", "/polls", body),
  closePoll: (slug: string) => request<void>("POST", `${at(slug)}/close`),
  deletePoll: (slug: string) => request<void>("DELETE", at(slug)),
  demo: (room: DemoRoom) => request<Poll>("POST", `/demo?room=${room}`),

  poll: (slug: string) => request<PollPage>("GET", at(slug)),
  vote: (slug: string, optionId: string) => request<Vote>("POST", `${at(slug)}/vote`, { optionId }),
  guess: (slug: string, percent: number | null) =>
    request<Vote>("POST", `${at(slug)}/guess`, { percent }),
};

export const messageOf = (error: unknown) =>
  error instanceof ApiError ? error.message : "Something went wrong. Try again.";

/** The live address. In production the socket goes straight to the Go server. */
export function liveUrl(slug: string) {
  const base = import.meta.env.VITE_LIVE_URL || window.location.origin;
  return `${base.replace(/^http/, "ws").replace(/\/$/, "")}/api${at(slug)}/live`;
}
