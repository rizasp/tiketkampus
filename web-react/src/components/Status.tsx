import { errorText, useI18n } from "../i18n/index.ts";

export function Loading() {
  return <p role="status">{useI18n().t.app.loading}</p>;
}

interface FailureProps { error: unknown; onRetry?: () => void }

export function Failure({ error, onRetry }: FailureProps) {
  const { t } = useI18n();
  return (
    <div role="alert">
      <p className="error">{errorText(t, error)}</p>
      {onRetry && (
        <button className="secondary" onClick={onRetry}>
          {t.app.retry}
        </button>
      )}
    </div>
  );
}
