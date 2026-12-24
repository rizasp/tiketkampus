import { useI18n } from "../i18n/index.ts";

export function When({ iso }: { iso: string }) {
  const { format } = useI18n();
  return <time dateTime={iso}>{format.date(iso)}</time>;
}
