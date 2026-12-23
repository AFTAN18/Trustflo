import { useEffect } from "react";
import { Navigate, Outlet, Route, Routes, useLocation } from "react-router";
import { Header } from "./components/Header";
import { Notice } from "./components/Notice";
import { WakeNotice } from "./components/WakeNotice";
import { useAuth } from "./lib/auth";
import { AuthPage } from "./pages/AuthPage";
import { Dashboard } from "./pages/Dashboard";
import { Landing } from "./pages/Landing";
import { NewPoll } from "./pages/NewPoll";
import { NotFound } from "./pages/NotFound";
import { ResultsPage } from "./pages/ResultsPage";
import { VotePage } from "./pages/VotePage";

function MembersOnly() {
  const { user, error, retry } = useAuth();
  const { pathname } = useLocation();
  if (error) return <Notice title="We couldn't check your login" message={error} onRetry={retry} />;
  if (user === undefined) return <p className="loading">Loading…</p>;
  return user ? <Outlet /> : <Navigate to="/login" replace state={{ from: pathname }} />;
}

export function App() {
  const { pathname } = useLocation();
  useEffect(() => {
    // Braces matter: new browsers return a promise here, which React rejects.
    window.scrollTo(0, 0);
  }, [pathname]);
  return (
    <>
      <a className="skip" href="#main">
        Skip to content
      </a>
      <Header />
      <main id="main" tabIndex={-1}>
        <Routes>
          <Route index element={<Landing />} />
          <Route path="login" element={<AuthPage key="login" mode="login" />} />
          <Route path="signup" element={<AuthPage key="signup" mode="signup" />} />
          <Route element={<MembersOnly />}>
            <Route path="polls" element={<Dashboard />} />
            <Route path="new" element={<NewPoll />} />
          </Route>
          <Route path="p/:slug" element={<VotePage />} />
          <Route path="p/:slug/results" element={<ResultsPage />} />
          <Route path="*" element={<NotFound />} />
        </Routes>
      </main>
      <WakeNotice />
    </>
  );
}
