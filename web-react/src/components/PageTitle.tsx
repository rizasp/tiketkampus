import { useEffect, useRef, type Ref } from "react";

interface PageTitleProps {
  children: string;
  ref?: Ref<HTMLHeadingElement>;
}

// Judul tab dan <h1> selalu sama. tabIndex={-1} membuat judul dapat
// menerima fokus dari kode, tetapi tidak menambah perhentian Tab.
export function PageTitle({ children, ref }: PageTitleProps) {
  const marker = useRef<HTMLSpanElement>(null);

  // Layout menaruh fokus di <main> bila judul belum ada karena data
  // masih dimuat. Begitu judul tampil, ia mengambil alih; kecuali
  // pengguna sudah berpindah ke tempat lain.
  useEffect(() => {
    const active = document.activeElement;
    if (active?.id === "content") marker.current?.closest("h1")?.focus();
  }, []);

  return (
    <>
      <title>{`${children} · TiketKampus`}</title>
      <h1 ref={ref} tabIndex={-1}>
        <span ref={marker}>{children}</span>
      </h1>
    </>
  );
}
