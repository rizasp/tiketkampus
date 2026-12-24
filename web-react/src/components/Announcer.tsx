import { useAnnouncement } from "../announce.ts";

// Wadahnya selalu ada; hanya isinya yang berganti.
export function Announcer() {
  const { id, text } = useAnnouncement();
  return (
    <div role="status" className="visually-hidden">
      {text && <p key={id}>{text}</p>}
    </div>
  );
}
