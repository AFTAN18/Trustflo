import type { ReactNode } from "react";

type Props = { title: string; message: string; onRetry?: () => void; children?: ReactNode };

export function Notice({ title, message, onRetry, children }: Props) {
  return (
    <section className="page narrow">
      <h1>{title}</h1>
      <p>{message}</p>
      {onRetry && (
        <button type="button" className="button" onClick={onRetry}>
          Try again
        </button>
      )}
      {children}
    </section>
  );
}
