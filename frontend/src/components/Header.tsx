import { startTransition, useState } from "react";
import { Link, useNavigate } from "react-router";
import { api, messageOf } from "../lib/api";
import { useAuth } from "../lib/auth";

export function Header() {
  const { user, setUser } = useAuth();
  const navigate = useNavigate();
  const [error, setError] = useState<string | null>(null);

  async function logOut() {
    try {
      await api.logout();
      setError(null);
      // Together, so a members' page can't send them to the login page first.
      startTransition(() => {
        void navigate("/");
        setUser(null);
      });
    } catch (e) {
      setError(messageOf(e));
    }
  }

  return (
    <header className="header">
      <Link to="/" className="brand">
        <img src="/favicon.svg" alt="" width="30" height="30" />
        Trustflo
      </Link>
      <nav aria-label="Main">
        {user ? (
          <>
            <Link to="/polls">Your polls</Link>
            <button type="button" className="link" onClick={logOut}>
              Log out
            </button>
          </>
        ) : (
          user === null && (
            <>
              <Link to="/login">Log in</Link>
              <Link to="/signup">Sign up</Link>
            </>
          )
        )}
      </nav>
      {error && <p role="alert">{error}</p>}
    </header>
  );
}
