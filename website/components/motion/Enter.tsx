"use client";

import { type ComponentPropsWithoutRef, type ElementType, useEffect, useRef } from "react";
import { useMotion } from "@/lib/motion-preference";

type Props<T extends ElementType> = { as?: T } & Omit<ComponentPropsWithoutRef<T>, "as">;

/**
 * Marks the moment a block comes into view. What moves, and how, is written on the elements
 * inside as `data-move` and described once in styles/enter.css. A block plays once.
 */
export function Enter<T extends ElementType = "div">({ as, ...rest }: Props<T>) {
  const Tag: ElementType = as ?? "div";
  const ref = useRef<HTMLElement>(null);
  const motion = useMotion();

  useEffect(() => {
    const el = ref.current;
    if (!el || !motion) return;
    const seen = new IntersectionObserver(
      ([entry]) => {
        if (!entry) return;
        /* Blocks already passed, by a link to a section for example, do not wait. */
        if (!entry.isIntersecting && entry.boundingClientRect.top > 0) return;
        el.dataset.entered = "";
        seen.disconnect();
      },
      { rootMargin: "0px 0px -14% 0px" },
    );
    seen.observe(el);
    return () => {
      seen.disconnect();
      delete el.dataset.entered;
    };
  }, [motion]);

  return <Tag ref={ref} data-enter="" {...rest} />;
}
