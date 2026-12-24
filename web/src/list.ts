import { getEvents, userMessage } from "./api.ts";
import { createPoster, createTime, find } from "./dom.ts";
import { categories, filterEvents, priceLabel } from "./events.ts";
import type { Event } from "./schema.ts";

const form = find("#filters", HTMLFormElement);
const search = find("#q", HTMLInputElement);
const category = find("#category", HTMLSelectElement);
const categoryField = find("#category-field", HTMLElement);
const list = find("#events", HTMLUListElement);
const status = find("#status", HTMLElement);
const retry = find("#retry", HTMLButtonElement);
const template = find("#event-card", HTMLTemplateElement);

const params = new URLSearchParams(location.search); // saat dibuka
let events: Event[] | undefined; // undefined: belum dimuat

function createCard(event: Event): DocumentFragment {
  const card = document.importNode(template.content, true);
  // Nama acara sudah tertulis di kartu, jadi alt posternya kosong.
  find(".card", HTMLElement, card).prepend(createPoster(event, ""));

  const link = find("h2 a", HTMLAnchorElement, card);
  link.textContent = event.title;
  link.href = `event.html?id=${event.id}`;

  find(".when", HTMLElement, card).append(createTime(event.starts_at));
  find(".venue", HTMLElement, card).textContent = event.venue;
  find(".price", HTMLElement, card).textContent =
    priceLabel(event.ticket_types);
  return card;
}

function render(events: readonly Event[]): void {
  const filters = { q: search.value, category: category.value };
  const found = filterEvents(events, filters);
  list.replaceChildren(...found.map(createCard));
  status.textContent = found.length > 0
    ? `${found.length} acara`
    : "Tidak ada acara yang cocok.";
}

function fillCategories(events: readonly Event[]): void {
  const names = categories(events);
  const options = names.map((name) => new Option(name, name));
  category.replaceChildren(new Option("Semua kategori", ""), ...options);
  const wanted = params.get("category") ?? "";
  if (names.includes(wanted)) category.value = wanted;
  categoryField.hidden = names.length < 2;
}

function writeURL(): void {
  const url = new URL(location.href);
  for (const { name, value } of [search, category]) {
    if (value) url.searchParams.set(name, value);
    else url.searchParams.delete(name);
  }
  history.replaceState(null, "", url);
}

async function load(): Promise<void> {
  retry.hidden = true;
  status.textContent = "Memuat acara...";
  try {
    events = await getEvents();
  } catch (err) {
    console.error(err);
    status.textContent =
      `Daftar acara gagal dimuat. ${userMessage(err)}`;
    retry.hidden = false;
    return;
  }
  fillCategories(events);
  writeURL();
  render(events);
}

form.addEventListener("input", () => {
  writeURL();
  if (events) render(events); // selama memuat, cukup simpan isiannya
});
form.addEventListener("submit", (event) => event.preventDefault());
retry.addEventListener("click", load);

search.value = params.get("q") ?? "";
load();
