const SLOW_MS = 4000;

let waiting = 0;
const listeners = new Set<() => void>();
const change = (by: number) => {
  waiting += by;
  for (const notify of listeners) notify();
};

/** Counts a request as slow once it has run for a few seconds, until it ends. */
export async function watchSlow<T>(request: Promise<T>): Promise<T> {
  let slow = false;
  const timer = setTimeout(() => {
    slow = true;
    change(1);
  }, SLOW_MS);
  try {
    return await request;
  } finally {
    clearTimeout(timer);
    if (slow) change(-1);
  }
}

export const isSlow = () => waiting > 0;
export function onSlowChange(notify: () => void) {
  listeners.add(notify);
  return () => {
    listeners.delete(notify);
  };
}
