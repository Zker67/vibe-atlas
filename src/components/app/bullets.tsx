import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

/**
 * Short notes, one thing a line, in small faint type: the conditions and
 * exceptions under a setting, or what a confirm is about to do.
 */
export function Bullets({ items, className }: { items: ReactNode[]; className?: string }) {
  const shown = items.filter(Boolean);
  if (shown.length === 0) return null;
  return (
    <ul
      className={cn(
        "flex flex-col gap-1 text-xs leading-relaxed text-muted-foreground [&>li]:relative [&>li]:pl-3 [&>li]:before:absolute [&>li]:before:top-[0.6em] [&>li]:before:left-0.5 [&>li]:before:size-1 [&>li]:before:rounded-full [&>li]:before:bg-muted-foreground/50",
        className,
      )}
    >
      {shown.map((item, i) => (
        <li key={i}>{item}</li>
      ))}
    </ul>
  );
}
