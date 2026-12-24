// Pengingat acara lewat Web Push. Tidak mengenal React.
import { getPushKey, subscribePush, unsubscribePush } from "./api/client.ts";
import type { Language } from "./i18n/format.ts";

export type ReminderState = "unsupported" | "install" | "denied"
  | "off" | "on";

const registration = () => navigator.serviceWorker.getRegistration();

export async function reminderState(): Promise<ReminderState> {
  if (!("serviceWorker" in navigator) || !await registration()) {
    return "unsupported"; // juga saat npm run dev
  }
  if (!("PushManager" in window)) {
    // Safari di iPhone: hanya untuk aplikasi di layar utama.
    return "standalone" in navigator ? "install" : "unsupported";
  }
  if (Notification.permission === "denied") return "denied";
  return await currentSubscription() ? "on" : "off";
}

async function currentSubscription() {
  const found = await registration();
  return await found?.pushManager.getSubscription() ?? null;
}

// Dipanggil dari klik: browser menolak permintaan izin tanpa klik.
export async function startReminders(lang: Language): Promise<void> {
  if (await Notification.requestPermission() !== "granted") return;
  const { pushManager } = await navigator.serviceWorker.ready;
  const subscription = await pushManager.subscribe({
    userVisibleOnly: true, applicationServerKey: await getPushKey() });
  const { endpoint, keys } = subscription.toJSON();
  try {
    await subscribePush({ endpoint: endpoint!, lang,
      keys: { p256dh: keys!["p256dh"]!, auth: keys!["auth"]! } });
  } catch (error) {
    await subscription.unsubscribe(); // server tidak tahu: batalkan
    throw error;
  }
}

export async function stopReminders(): Promise<void> {
  if (!("serviceWorker" in navigator)) return;
  const subscription = await currentSubscription();
  if (!subscription) return;
  await subscription.unsubscribe(); // berlaku walaupun server mati
  await unsubscribePush(subscription.endpoint);
}
