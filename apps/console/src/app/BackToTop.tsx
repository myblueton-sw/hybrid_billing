import { useEffect, useRef, useState } from "react";

export function BackToTop({ label }: { label: string }) {
  const button = useRef<HTMLButtonElement>(null);
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    const main = button.current?.closest("main");
    if (!main) return;
    const measure = () => setVisible(main.offsetHeight > window.innerHeight * 1.5);
    const observer = new ResizeObserver(measure);
    observer.observe(main);
    window.addEventListener("resize", measure);
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", measure);
    };
  }, []);
  return (
    <button
      type="button"
      className="back-to-top"
      hidden={!visible}
      ref={button}
      onClick={event => {
        event.currentTarget.closest("main")?.focus({ preventScroll: true });
        window.scrollTo({ top: 0, behavior: "instant" });
      }}
    >
      {label}
    </button>
  );
}
