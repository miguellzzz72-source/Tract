/** Where the visitor's own choice is kept. Absent means: follow the operating system. */
export const MOTION_KEY = "tract-motion";

/**
 * Runs in the head, before first paint, so the page never flashes from one version to the other.
 * CSS shows the complete static page unless `data-motion` is "full". If the bundle never arrives,
 * the timer returns to that static page, so nothing can stay hidden waiting for an animation.
 */
export const motionScript = `(function(d,s,r){d.js="";try{s=localStorage.getItem("${MOTION_KEY}")}catch(e){}
r=matchMedia("(prefers-reduced-motion: reduce)").matches;if(s!=="full"&&s!=="reduced")s="";
d.motion=s||(r?"reduced":"full");if(r&&!s)d.motionAsk="";
setTimeout(function(){if(!("live" in d))d.motion="reduced"},6000)})(document.documentElement.dataset)`;
