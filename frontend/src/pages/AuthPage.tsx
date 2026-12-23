import { useState, type FormEvent } from "react";
import { Link, Navigate, useLocation } from "react-router";
import { api, messageOf } from "../lib/api";
import { useAuth } from "../lib/auth";

export function AuthPage({ mode }: { mode: "login" | "signup" }) {
  const { user, setUser } = useAuth();
  const location = useLocation();
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const signingUp = mode === "signup";

  if (user) {
    const from = (location.state as { from?: string } | null)?.from;
    return <Navigate to={from ?? (signingUp ? "/new" : "/polls")} replace />;
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const field = (name: string) => String(form.get(name) ?? "");
    const login = { email: field("email"), password: field("password") };
    setBusy(true);
    setError(null);
    try {
      setUser(await (signingUp ? api.signup({ name: field("name"), ...login }) : api.login(login)));
    } catch (e) {
      setError(messageOf(e));
      setBusy(false);
    }
  }

  return (
    <section className="page narrow">
      <title>{signingUp ? "Sign up | Trustflo" : "Log in | Trustflo"}</title>
      <h1>{signingUp ? "Create your account" : "Welcome back"}</h1>
      <p>{signingUp ? "You need one to create polls. Voters don't." : "Log in to see and create your polls."}</p>
      <form onSubmit={submit} className="form">
        {signingUp && (
          <label>
            Name
            <input name="name" autoComplete="name" required maxLength={60} />
          </label>
        )}
        <label>
          Email
          <input name="email" type="email" autoComplete="email" required maxLength={254} />
        </label>
        <label>
          Password
          <input
            name="password"
            type="password"
            autoComplete={signingUp ? "new-password" : "current-password"}
            required
            minLength={signingUp ? 8 : undefined}
            maxLength={72}
            aria-describedby={signingUp ? "password-hint" : undefined}
          />
          {signingUp && (
            <span id="password-hint" className="note">
              At least 8 characters
            </span>
          )}
        </label>
        {error && (
          <p role="alert" className="error">
            {error}
          </p>
        )}
        <button className="button" disabled={busy}>
          {signingUp ? "Create account" : "Log in"}
        </button>
      </form>
      <p>
        {signingUp ? "Already have an account? " : "New here? "}
        <Link to={signingUp ? "/login" : "/signup"} state={location.state}>
          {signingUp ? "Log in" : "Create an account"}
        </Link>
      </p>
    </section>
  );
}
