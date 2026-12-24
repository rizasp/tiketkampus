import { useState } from "react";
import type { Event } from "../api/client.ts";

interface PosterProps { event: Event; alt: string }

export function Poster({ event, alt }: PosterProps) {
  const [broken, setBroken] = useState(false);
  if (broken) return null;
  const src = event.poster_url
    ?? `${import.meta.env.BASE_URL}posters/${event.id}.svg`;
  return <img src={src} alt={alt} width={640} height={360}
    onError={() => setBroken(true)} />;
}
