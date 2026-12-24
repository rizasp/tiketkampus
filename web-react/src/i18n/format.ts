import type { Price } from "../events.ts";
import type { Messages } from "./id.ts";

export type Language = "id" | "en";

const locales = { id: "id-ID", en: "en-GB" };

export function createFormat(lang: Language, t: Messages) {
  const date = new Intl.DateTimeFormat(locales[lang], {
    dateStyle: "full", timeStyle: "short",
    timeZone: "Asia/Jakarta", // waktu di tempat acara
  });
  const time = new Intl.DateTimeFormat(locales[lang], {
    dateStyle: "medium", timeStyle: "short", timeZone: "Asia/Jakarta",
  });
  const number = new Intl.NumberFormat(locales[lang]);

  // EYD: Rp tanpa spasi. Intl menyisipkan spasi, jadi kita tulis sendiri.
  const rupiah = (amount: number) =>
    amount === 0 ? t.price.free : `Rp${number.format(amount)}`;

  return {
    rupiah,
    date: (iso: string) => `${date.format(new Date(iso))} WIB`,
    time: (at: number) => `${time.format(at)} WIB`,
    price(price: Price): string {
      switch (price.kind) {
        case "none": return "";
        case "sold-out": return t.price.soldOut;
        case "from": return t.price.from(rupiah(price.amount));
        case "exact": return rupiah(price.amount);
      }
    },
  };
}
