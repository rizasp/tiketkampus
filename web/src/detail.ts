import { ApiError, getEvent, userMessage } from "./api.ts";
import { createPoster, createTime, find } from "./dom.ts";
import { formatRupiah } from "./events.ts";
import type { Event, TicketType } from "./schema.ts";

const page = find("#event", HTMLElement);
const form = find("form", HTMLFormElement, page);
const choices = find("#ticket-types", HTMLFieldSetElement);
const noTickets = find("#no-tickets", HTMLElement);
const status = find("#status", HTMLElement);
const retry = find("#retry", HTMLButtonElement);
const template = find("#ticket-option", HTMLTemplateElement);

function createOption(type: TicketType): DocumentFragment {
  const option = document.importNode(template.content, true);
  const input = find("input", HTMLInputElement, option);
  input.value = String(type.id);
  input.disabled = type.left === 0;
  find(".name", HTMLElement, option).textContent = type.name;
  find(".price", HTMLElement, option).textContent =
    formatRupiah(type.price);
  find(".left", HTMLElement, option).textContent =
    type.left === 0 ? "habis" : `sisa ${type.left}`;
  return option;
}

function render(event: Event): void {
  document.title = `${event.title} · TiketKampus`;
  find("h1", HTMLElement, page).textContent = event.title;
  find(".when", HTMLElement, page)
    .replaceChildren(createTime(event.starts_at));
  find(".venue", HTMLElement, page).textContent = event.venue;
  find(".description", HTMLElement, page).textContent = event.description;

  page.querySelector("img")?.remove(); // sisa percobaan sebelumnya
  const poster = createPoster(event, `Poster ${event.title}`);
  find(".meta", HTMLElement, page).after(poster);

  const types = event.ticket_types;
  form.hidden = types.length === 0;
  noTickets.hidden = types.length > 0;
  const legend = find("legend", HTMLElement, choices);
  choices.replaceChildren(legend, ...types.map(createOption));
  find("[type=submit]", HTMLButtonElement, form).disabled =
    types.every((type) => type.left === 0);

  status.hidden = true;
  page.hidden = false;
}

async function load(): Promise<void> {
  page.hidden = true;
  retry.hidden = true;
  status.hidden = false;
  status.textContent = "Memuat acara...";
  const id = Number(new URLSearchParams(location.search).get("id"));
  try {
    render(await getEvent(id));
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) {
      status.textContent = "Acara tidak ditemukan.";
      return;
    }
    console.error(err);
    status.textContent = `Acara gagal dimuat. ${userMessage(err)}`;
    retry.hidden = false;
  }
}

retry.addEventListener("click", load);
load();
