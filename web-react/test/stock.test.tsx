import { act, screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { FakeEventSource, open } from "./server.tsx";

const types = (left: number) => ({ items: [
  { id: 2, name: "Mahasiswa", price: 25000, left }] });

test("sisa kuota mengikuti aliran; hanya pilihan sendiri dikabarkan",
  async () => {
    const { user, unmount } = open("/events/1");
    const radio = await screen.findByRole("radio", { name: /Mahasiswa/ });
    const [source] = FakeEventSource.all;
    expect(source!.url).toBe("/api/v1/events/1/ticket-types/stream");

    act(() => source!.send(types(2)));
    await screen.findByText("sisa 2");
    await user.click(radio);
    await user.selectOptions(screen.getByLabelText("Jumlah"), "2");
    act(() => source!.send(types(1)));
    await screen.findByText(
      "Tiket Mahasiswa tinggal 1. Jumlahnya disesuaikan.");

    unmount();
    expect(source!.closed).toBe(true);
  });
