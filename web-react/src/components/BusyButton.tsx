import type { ComponentProps } from "react";

interface BusyButtonProps extends ComponentProps<"button"> {
  busy: boolean;
}

// Pengganti disabled selama menunggu server. Tombol disabled kehilangan
// fokus; tombol ini tetap memegangnya, hanya mengabaikan ketukan.
export function BusyButton({ busy, onClick, ...button }: BusyButtonProps) {
  return (
    <button {...button} aria-disabled={busy} onClick={(event) => {
      if (busy) event.preventDefault(); // juga menahan submit
      else onClick?.(event);
    }} />
  );
}
