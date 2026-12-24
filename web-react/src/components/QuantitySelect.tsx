import type { ComponentProps } from "react";

interface QuantitySelectProps
  extends Omit<ComponentProps<"select">, "value" | "onChange"> {
  value: number;
  max: number;
  onChange: (value: number) => void;
}

export function QuantitySelect(
  { value, max, onChange, ...select }: QuantitySelectProps,
) {
  return (
    <select {...select} value={value}
      onChange={(e) => onChange(Number(e.target.value))}>
      {Array.from({ length: max }, (_, i) =>
        <option key={i}>{i + 1}</option>)}
    </select>
  );
}
