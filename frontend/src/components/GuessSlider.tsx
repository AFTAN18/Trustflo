import { useId, type CSSProperties } from "react";

type Props = {
  value: number;
  onChange: (value: number) => void;
  label: string;
  unit: "%" | "people";
  disabled?: boolean;
};

export function GuessSlider({ value, onChange, label, unit, disabled }: Props) {
  const id = useId();
  return (
    <div className="guess">
      <label htmlFor={id}>{label}</label>
      <output htmlFor={id} className="guess-value">
        {value}
        {unit === "%" ? "%" : <small> {value === 1 ? "person" : "people"}</small>}
      </output>
      <input
        id={id}
        type="range"
        min={0}
        max={100}
        value={value}
        disabled={disabled}
        aria-valuetext={unit === "%" ? `${value} percent` : `${value} of 100 people`}
        onChange={(e) => onChange(Number(e.target.value))}
        style={{ "--fill": `${value}%` } as CSSProperties}
      />
    </div>
  );
}
