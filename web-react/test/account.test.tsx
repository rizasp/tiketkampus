import { screen, waitFor, within } from "@testing-library/react";
import { beforeEach, expect, test, vi } from "vitest";
import { useCart } from "../src/cart.ts";
import * as file from "../src/saveFile.ts";
import { loadTickets, saveTickets } from "../src/savedTickets.ts";
import "fake-indexeddb/auto";
import { open, state } from "./server.tsx";

beforeEach(() => {
  HTMLDialogElement.prototype.showModal = function () { this.open = true; };
  HTMLDialogElement.prototype.close = function () { this.open = false; };
  state.signedIn = true;
});

test("izin kabar acara kosong sampai dicentang, dan mudah dicabut",
  async () => {
    const { user } = open("/account");
    const box = await screen.findByRole<HTMLInputElement>("checkbox");
    await waitFor(() => expect(box.disabled).toBe(false));
    expect(box.checked).toBe(false);
    await user.click(box);
    await screen.findByText("Kabar acara dinyalakan.");
    expect(state.newsletter).toBe(true);
    await user.click(box);
    await screen.findByText("Kabar acara dimatikan.");
    expect(state.newsletter).toBe(false);
  });

test("mengunduh data meminta kata sandi", async () => {
  const save = vi.spyOn(file, "saveFile").mockReturnValue();
  const { user } = open("/account");
  const form = within(await screen.findByRole("form",
    { name: "Unduh data saya" }));
  await user.type(form.getByLabelText("Kata sandi"), "salah{Enter}");
  await form.findByText("Kata sandi salah.");
  expect(save).not.toHaveBeenCalled();
  await user.clear(form.getByLabelText("Kata sandi"));
  await user.type(form.getByLabelText("Kata sandi"), "benar{Enter}");
  await screen.findByText("Data sudah diunduh.");
  expect(save.mock.calls[0]?.[1]).toMatchObject({ account: { id: 4 } });
});

test("menghapus akun membersihkan browser ini juga", async () => {
  await saveTickets({ user: { id: 4, name: "Rina" }, orders: [],
    savedAt: 1 });
  useCart.getState().add(1, 1, 1);
  const { user } = open("/account");
  await user.click(await screen.findByRole("button",
    { name: "Hapus akun" }));
  const dialog = within(screen.getByRole("dialog"));
  await user.type(dialog.getByLabelText("Kata sandi"), "benar");
  await user.click(dialog.getByRole("button",
    { name: "Hapus untuk selamanya" }));
  await screen.findByRole("heading", { name: "Akun sudah dihapus" });
  screen.getByRole("link", { name: "privasi@x.example" });
  await screen.findByRole("link", { name: "Masuk" });
  expect(state.erased).toBe(true);
  expect(await loadTickets()).toBeNull();
  expect(useCart.getState().items).toEqual([]);
});
