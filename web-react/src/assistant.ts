// Percakapan dengan asisten: hanya di memori halaman ini. Riwayat untuk
// model disimpan server dan dikenali dari conversation_id.
import { useEffect, useRef, useState } from "react";
import * as api from "./api/client.ts";

export interface Turn {
  question: string;
  text: string;
  state: "writing" | "done" | "cut" | "stopped" | "failed";
  searching?: "events" | "info";
  id?: string;
  sources: api.AssistantSource[];
  offers: api.AssistantOffer[];
  results?: api.AssistantResult[]; // pengganti jawaban saat model mati
  error?: unknown;
  rating?: 1 | -1;
}

export function useAssistant(onDone: (turn: Turn) => void) {
  const [turns, setTurns] = useState<readonly Turn[]>([]);
  const conversation = useRef<string>(undefined);
  const request = useRef<AbortController>(undefined);
  useEffect(() => () => request.current?.abort(), []); // pindah halaman

  const change = (index: number, part: Partial<Turn>) =>
    setTurns((all) => all.map((turn, i) =>
      i === index ? { ...turn, ...part } : turn));

  async function ask(question: string) {
    const index = turns.length;
    let turn: Turn = { question, text: "", state: "writing",
      sources: [], offers: [] };
    setTurns([...turns, turn]);
    const set = (part: Partial<Turn>) => {
      turn = { ...turn, ...part };
      change(index, part);
    };
    const controller = new AbortController();
    request.current = controller;
    try {
      const events = api.askAssistant(question, conversation.current,
        controller.signal);
      for await (const { name, data } of events) {
        switch (name) {
          case "start":
            conversation.current = data.conversation_id;
            break;
          case "status": // teks sebelum mencari bukan jawabannya
            set({ searching: data, text: "" });
            break;
          case "text":
            set({ searching: undefined, text: turn.text + data });
            break;
          case "offer":
            set({ offers: [...turn.offers, data] });
            break;
          case "done":
            set({ id: data.id, sources: data.sources,
              state: data.cut ? "cut" : "done" });
            break;
          case "results":
            set({ results: data, state: "done" });
            break;
          case "error":
            set({ state: "failed" });
        }
      }
      // Aliran selesai tanpa penutup: koneksinya putus di tengah jalan.
      if (turn.state === "writing") set({ state: "failed" });
    } catch (error) {
      set(controller.signal.aborted ? { state: "stopped" }
        : { state: "failed", error });
    }
    if (!controller.signal.aborted) onDone(turn);
  }

  return {
    turns,
    busy: turns.at(-1)?.state === "writing",
    ask: (question: string) => { void ask(question); },
    stop: () => request.current?.abort(),
    rate(index: number, rating: 1 | -1) {
      const id = turns[index]?.id;
      if (!id) return;
      change(index, { rating });
      api.rateAnswer(id, rating).catch(() =>
        change(index, { rating: undefined }));
    },
    async forget() {
      if (conversation.current) {
        await api.forgetConversation(conversation.current);
      }
      conversation.current = undefined;
      setTurns([]);
    },
  };
}
