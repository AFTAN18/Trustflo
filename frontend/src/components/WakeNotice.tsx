import { useSyncExternalStore } from "react";
import { isSlow, onSlowChange } from "../lib/slow";

/** The free server sleeps when unused, so a first visit can wait a while. */
export function WakeNotice() {
  const slow = useSyncExternalStore(onSlowChange, isSlow);
  return (
    <output className="wake">
      {slow && (
        <span>
          <strong>Waking up the server.</strong> This can take up to a minute after a quiet spell.
        </span>
      )}
    </output>
  );
}
