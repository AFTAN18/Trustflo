import { createContext, use, useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { api, ApiError, messageOf, type User } from "./api";

type Auth = {
  /** Undefined while we check, null when logged out. */
  user: User | null | undefined;
  error: string | null;
  setUser: (user: User | null) => void;
  retry: () => void;
};

const AuthContext = createContext<Auth | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>();
  const [error, setError] = useState<string | null>(null);

  const check = useCallback(() => {
    api.me().then(setUser, (e) => {
      if (e instanceof ApiError && e.status === 401) setUser(null);
      else setError(messageOf(e));
    });
  }, []);
  useEffect(check, [check]);

  const retry = useCallback(() => {
    setError(null);
    check();
  }, [check]);

  const value = useMemo(() => ({ user, error, setUser, retry }), [user, error, retry]);
  return <AuthContext value={value}>{children}</AuthContext>;
}

export function useAuth() {
  const auth = use(AuthContext);
  if (!auth) throw new Error("useAuth must be used inside AuthProvider");
  return auth;
}
