import { type IconName, icons } from "@/lib/docs/nav";

export const Icon = ({ name, className }: { name: IconName; className?: string }) => (
  <svg className={className} viewBox="0 0 20 20" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="1.4" strokeLinejoin="round" strokeLinecap="square" aria-hidden="true">
    <path d={icons[name]} />
  </svg>
);
