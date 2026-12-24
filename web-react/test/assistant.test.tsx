import { screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, test } from "vitest";
import { useCart } from "../src/cart.ts";
import { open, state } from "./server.tsx";

const start = ["start", { id: "m1", conversation_id: "c1" }] as
  [string, unknown];
const done = ["done", { id: "m1", cut: false,
  sources: [{ event_id: 1, title: "Seminar Web" }] }] as [string, unknown];

beforeEach(() => { state.signedIn = true; });

async function ask(question: string) {
  const page = open("/assistant");
  await page.user.type(await screen.findByLabelText("Pertanyaan"),
    `${question}{Enter}`);
  return page;
}

test("jawaban tampil sebagai teks, beserta sumber dan penilaian",
  async () => {
    state.reply = [start, ["text", "Sebentar..."], ["status", "events"],
      ["text", "Seminar Web, "], ["text", "é <img src=x>\n\n**aula**"],
      done];
    const { user, container } = await ask("seminar?");
    const link = await screen.findByRole("link", { name: "Seminar Web" });
    expect(link.getAttribute("href")).toBe("/events/1");
    const answer = container.querySelector(".answer")!;
    expect(answer.textContent).toBe(
      "Seminar Web, é <img src=x>\n\n**aula**");
    expect(answer.querySelector("img")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Membantu" }));
    expect(state.rating).toBe(1);
    // Pertanyaan lanjutan membawa ID percakapan, bukan riwayatnya.
    await user.type(screen.getByLabelText("Pertanyaan"), "kapan?{Enter}");
    await waitFor(() => expect(state.questions).toEqual([
      { question: "seminar?" },
      { question: "kapan?", conversation_id: "c1" }]));
    await user.click(await screen.findByRole("button",
      { name: "Hapus percakapan" }));
    await waitFor(() => expect(screen.queryByText("seminar?")).toBeNull());
    expect(state.forgotten).toBe(true);
  });

test("tawaran baru masuk keranjang setelah tombolnya ditekan",
  async () => {
    state.reply = [start, ["offer", { event_id: 1, ticket_type_id: 2,
      event_title: "Seminar Web", name: "Mahasiswa", price: 25000,
      left: 3, quantity: 2 }], ["text", "Tekan tombolnya."], done];
    const { user, router } = await ask("beli 2 tiket mahasiswa");
    const button = await screen.findByRole("button",
      { name: "Tambah ke keranjang" });
    expect(useCart.getState().items).toEqual([]);
    await user.click(button);
    expect(useCart.getState().items).toMatchObject([
      { eventId: 1, ticketTypeId: 2, quantity: 2 }]);
    expect(router.state.location.pathname).toBe("/cart");
    expect(state.orders).toEqual([]);
  });

test("berhenti: teks yang sudah ada tetap, tombol kembali", async () => {
  state.reply = [start, ["text", "Ada tiga acara"]];
  state.hang = true;
  const { user } = await ask("acara?");
  await screen.findByText("Ada tiga acara");
  await user.click(screen.getByRole("button", { name: "Berhenti" }));
  await screen.findByText("Dihentikan.");
  screen.getByText("Ada tiga acara");
  expect(document.activeElement).toBe(screen.getByLabelText("Pertanyaan"));
});

test("aliran yang putus tanpa penutup dianggap gagal", async () => {
  state.reply = [start, ["text", "Tiketnya Rp"]];
  await ask("harga?");
  await screen.findByText("Jawabannya terputus. Coba tanyakan lagi.",
    { selector: ".error" });
});

test("model mati: hasil pencarian biasa menggantikan jawaban",
  async () => {
    state.reply = [start, ["results", [{ id: 1, title: "Seminar Web",
      venue: "Aula", starts_at: "2099-02-13T09:00:00+07:00" }]]];
    await ask("seminar");
    await screen.findByRole("link", { name: "Seminar Web" });
  });

test("jatah habis", async () => {
  state.quota = false;
  await ask("lagi");
  await screen.findByText(
    "Jatah pertanyaan hari ini habis. Coba besok.");
});
