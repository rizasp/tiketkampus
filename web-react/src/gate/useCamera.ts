import { useEffect, useRef, useState } from "react";

const PAUSE = 120; // antara dua gambar, dalam milidetik
const WIDTH = 640; // cukup untuk QR; gambar besar hanya lebih lambat

// Menyalakan kamera belakang selama on, dan memberikan gambarnya satu per
// satu: gambar berikutnya baru diambil sesudah yang ini selesai dibaca.
export function useCamera(on: boolean,
  read: (image: ImageData) => Promise<void>) {
  const video = useRef<HTMLVideoElement>(null);
  const [error, setError] = useState<unknown>();
  const reader = useRef(read);
  useEffect(() => { reader.current = read; });

  useEffect(() => {
    const element = video.current;
    if (!on || !element) return;
    const stop = new AbortController();
    setError(undefined);
    (async () => {
      const stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: "environment", width: { ideal: 1280 } } });
      stop.signal.addEventListener("abort", () => {
        for (const track of stream.getTracks()) track.stop();
        element.srcObject = null;
      });
      if (stop.signal.aborted) {
        for (const track of stream.getTracks()) track.stop();
        return;
      }
      element.srcObject = stream;
      await element.play();
      while (!stop.signal.aborted) {
        if (element.videoWidth > 0 && !document.hidden) {
          await reader.current(pixels(element, element.videoWidth,
            element.videoHeight, WIDTH));
        }
        await new Promise((resolve) => { setTimeout(resolve, PAUSE); });
      }
    })().catch((err) => { if (!stop.signal.aborted) setError(err); });
    return () => stop.abort();
  }, [on]);
  return { video, error };
}

export function pixels(source: CanvasImageSource, width: number,
  height: number, max: number): ImageData {
  const scale = Math.min(1, max / width);
  const canvas = new OffscreenCanvas(Math.round(width * scale),
    Math.round(height * scale));
  const context = canvas.getContext("2d", { willReadFrequently: true })!;
  context.drawImage(source, 0, 0, canvas.width, canvas.height);
  return context.getImageData(0, 0, canvas.width, canvas.height);
}
