import { encode } from "uqr";
import { useI18n } from "../i18n/index.ts";

interface TicketCodesProps {
  codes: readonly string[];
  passes?: readonly string[]; // isi QR bertanda tangan (Bab 26)
}

export function TicketCodes({ codes, passes }: TicketCodesProps) {
  const { t } = useI18n();
  return (
    <>
      <h3>{t.tickets.codes}</h3>
      <ul className="codes">
        {codes.map((code, i) => (
          <li key={code}>
            <QrCode text={passes?.[i] || code} /><code>{code}</code>
          </li>
        ))}
      </ul>
    </>
  );
}

// Digambar di perangkat: tidak perlu jaringan, dan kode tiket tidak
// dikirim ke layanan pembuat QR milik pihak lain.
function QrCode({ text }: { text: string }) {
  const { size, data } = encode(text, { ecc: "M", border: 4 });
  const path = data.flatMap((row, y) => row.map((dark, x) =>
    dark ? `M${x} ${y}h1v1h-1z` : "")).join("");
  return (
    <svg className="qr" viewBox={`0 0 ${size} ${size}`} aria-hidden="true">
      <path d={path} />
    </svg>
  );
}
