import type { CSSProperties } from "react";

const ROWS = 2;
const PER_ROW = 50;

type Props = {
  /** How many of the 100 figures turn around. */
  percent: number;
  /** Where to draw the guess line, if there is one. */
  marker?: number | null;
  strong?: boolean;
};

/** 100 people standing for 100% of voters. Two rows, so each column is 2%. */
export function Crowd({ percent, marker, strong = false }: Props) {
  return (
    <div className={`crowd ${strong ? "crowd-strong" : ""}`} aria-hidden="true">
      <svg viewBox="0 0 1000 48" focusable="false">
        {Array.from({ length: ROWS * PER_ROW }, (_, i) => {
          const column = Math.floor(i / ROWS);
          return (
            <g key={i} transform={`translate(${column * 20 + 10} ${(i % ROWS) * 24 + 12})`}>
              <g className={i < percent ? "person faces" : "person"} style={{ "--i": i } as CSSProperties}>
                <ellipse className="person-body" cy="1.2" rx="8.4" ry="4.6" />
                <circle className="person-head" cy="-1.2" r="4.6" />
              </g>
            </g>
          );
        })}
      </svg>
      {marker != null && <span className="crowd-marker" style={{ left: `${marker}%` }} />}
    </div>
  );
}
