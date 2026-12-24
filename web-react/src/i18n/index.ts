import { useEffect } from "react";
import { create } from "zustand";
import { ApiError } from "../api/client.ts";
import { en } from "./en.ts";
import { createFormat, type Language } from "./format.ts";
import { id, type Messages } from "./id.ts";

const STORAGE = "tiketkampus-lang";
const messages: Record<Language, Messages> = { id, en };
const formats = {
  id: createFormat("id", id), en: createFormat("en", en),
};

export function pickLanguage(preferred: readonly string[]): Language {
  const codes = preferred.map((tag) => tag.split("-")[0]?.toLowerCase());
  return codes.find((code) => code === "id" || code === "en") ?? "id";
}

const useLanguage = create<{ lang: Language }>(() => {
  const saved = localStorage.getItem(STORAGE);
  return { lang: pickLanguage(saved ? [saved] : navigator.languages) };
});

export function setLanguage(lang: Language): void {
  localStorage.setItem(STORAGE, lang);
  useLanguage.setState({ lang });
}

export function useI18n() {
  const { lang } = useLanguage();
  return { lang, t: messages[lang], format: formats[lang] };
}

export function useDocumentLanguage(): void {
  const { lang } = useLanguage();
  useEffect(() => { document.documentElement.lang = lang; }, [lang]);
}

// Jenis masalah menentukan pesannya, bukan teks dari server.
export function errorText(t: Messages, error: unknown): string {
  const kind = error instanceof ApiError ? error.kind : "other";
  const texts: Record<string, string> = t.errors;
  return texts[kind] ?? t.errors.other;
}
