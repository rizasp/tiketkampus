import {
  queryOptions, useMutation, useQuery, useQueryClient,
} from "@tanstack/react-query";
import { useI18n } from "../i18n/index.ts";
import {
  reminderState, startReminders, stopReminders,
} from "../reminders.ts";
import { BusyButton } from "./BusyButton.tsx";
import { Failure } from "./Status.tsx";

const stateQuery = queryOptions({
  queryKey: ["reminders"], queryFn: reminderState, staleTime: 0 });

export function Reminders() {
  const { t, lang } = useI18n();
  const client = useQueryClient();
  const { data: state } = useQuery(stateQuery);
  const change = useMutation({
    mutationFn: () =>
      state === "on" ? stopReminders() : startReminders(lang),
    onSettled: () => client.invalidateQueries(stateQuery),
  });

  if (!state || state === "unsupported") return null;
  return (
    <section className="panel" aria-labelledby="reminders-title">
      <h2 id="reminders-title">{t.reminders.title}</h2>
      <p role="status">{t.reminders[state]}</p>
      {(state === "on" || state === "off") && (
        <BusyButton className="secondary" busy={change.isPending}
          onClick={() => change.mutate()}>
          {state === "on" ? t.reminders.stop : t.reminders.start}
        </BusyButton>
      )}
      {change.error && <Failure error={change.error} />}
    </section>
  );
}
