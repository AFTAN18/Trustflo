import { useDemo } from "../lib/useDemo";

export function DemoButton({ className = "button" }: { className?: string }) {
  const { open, opening, error } = useDemo();
  return (
    <>
      <button type="button" className={className} onClick={() => open("quiet")} disabled={opening !== null}>
        {opening ? "Opening the room…" : "Try a live room"}
      </button>
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
    </>
  );
}
