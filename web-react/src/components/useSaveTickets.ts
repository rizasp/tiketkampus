import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";
import { latestOrdersQuery, meQuery } from "../api/queries.ts";
import { saveTickets, usable } from "../savedTickets.ts";

// Dipasang di Layout, bukan di halaman tiket: tiket harus tersimpan
// sebelum pengguna membutuhkannya, bukan saat ia pertama kali mencari.
export function useSaveTickets(): void {
  const { data: user } = useQuery(meQuery);
  const { data: orders, dataUpdatedAt } = useQuery({
    ...latestOrdersQuery, enabled: Boolean(user) });

  useEffect(() => {
    if (!user || !orders) return;
    saveTickets({
      user: { id: user.id, name: user.name },
      orders: usable(orders, Date.now()),
      savedAt: dataUpdatedAt,
    }).then(keep, console.error);
  }, [user, orders, dataUpdatedAt]);
}

// Minta browser tidak menghapusnya saat ruang simpan menipis. Hanya
// untuk aplikasi yang dipasang; di tab biasa pengguna tidak diganggu.
async function keep(): Promise<void> {
  if (matchMedia("(display-mode: standalone)").matches) {
    await navigator.storage?.persist?.();
  }
}
