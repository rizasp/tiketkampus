// Membaca server-sent events dari fetch. EventSource hanya mengenal GET,
// sedangkan pertanyaan dikirim dengan POST.
export async function* readEvents(
  body: ReadableStream<BufferSource>,
): AsyncGenerator<{ name: string; data: unknown }> {
  const reader = body.pipeThrough(new TextDecoderStream()).getReader();
  let rest = "";
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) return;
      // Satu peristiwa dapat terpotong di antara dua kiriman jaringan.
      const parts = (rest + value).split("\n\n");
      rest = parts.pop() ?? "";
      for (const part of parts) {
        const [, name, data] = /^event: (.*)\ndata: (.*)$/.exec(part) ?? [];
        if (name && data) yield { name, data: JSON.parse(data) };
      }
    }
  } finally {
    void reader.cancel().catch(() => {}); // berhenti sebelum habis
  }
}
