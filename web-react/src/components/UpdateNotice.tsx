import { useI18n } from "../i18n/index.ts";
import { applyUpdate, useUpdate } from "../pwa.ts";

// Pengguna yang memilih saatnya: memuat ulang di tengah pengisian
// formulir menghapus pekerjaannya.
export function UpdateNotice() {
  const { t } = useI18n();
  const { waiting } = useUpdate();
  return (
    <div role="status">
      {waiting && (
        <p className="panel notice">
          {t.app.update}{" "}
          <button className="link" onClick={applyUpdate}>
            {t.app.reload}
          </button>
        </p>
      )}
    </div>
  );
}
