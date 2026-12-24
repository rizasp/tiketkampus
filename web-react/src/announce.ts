// Pesan singkat untuk pembaca layar, dibacakan <Announcer /> di Layout.
import { create } from "zustand";

interface Announcement { id: number; text: string }

export const useAnnouncement = create<Announcement>(() =>
  ({ id: 0, text: "" }));

// id membuat pesan yang sama tetap dibacakan bila terjadi dua kali.
// Pesan dihapus setelah dibacakan: bila dibiarkan, ia terdengar lagi
// ketika sebuah dialog ditutup.
export function announce(text: string): void {
  const id = useAnnouncement.getState().id + 1;
  useAnnouncement.setState({ id, text });
  setTimeout(() => {
    if (useAnnouncement.getState().id === id) {
      useAnnouncement.setState({ text: "" });
    }
  }, 3000);
}
