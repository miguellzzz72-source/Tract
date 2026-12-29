"use client";

import { useGSAP } from "@gsap/react";
import gsap from "gsap";
import { ScrollTrigger } from "gsap/ScrollTrigger";

gsap.registerPlugin(useGSAP, ScrollTrigger);

/** GSAP twins of the CSS easings in tokens.css. */
export const ease = { land: "expo.out", travel: "power3.inOut", drop: "power2.in" } as const;

export { gsap, ScrollTrigger, useGSAP };
