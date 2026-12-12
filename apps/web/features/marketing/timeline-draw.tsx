"use client";

import { useState } from "react";
import { TIMELINE, TimelineList } from "./previews";
import { prefersReducedMotion, useInViewOnce } from "./reveal";

/** The integrity timeline, its events appearing one by one when scrolled into view. */
export function TimelineDraw() {
  const [visible, setVisible] = useState<number>(TIMELINE.length);
  const ref = useInViewOnce(() => {
    if (prefersReducedMotion()) return;
    setVisible(0);
    let n = 0;
    const t = setInterval(() => {
      n += 1;
      setVisible(n);
      if (n >= TIMELINE.length) clearInterval(t);
    }, 450);
  });
  return (
    <div ref={ref} aria-hidden>
      <TimelineList visible={visible} />
    </div>
  );
}
