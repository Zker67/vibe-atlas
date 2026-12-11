import { useEffect, useRef, type FocusEvent } from "react";
import { Atlas } from "@/mygo";

type Kind = "note" | "description";

const tell = (kind: Kind, id: number, on: boolean) => void Atlas.setEditing(kind, id, on).catch(() => {});

/** How often the app hears again that the user still writes: it forgets after ten minutes. */
const AGAIN = 60_000;

/**
 * Tells the app while the user writes in a text, so AI apps (through MCP)
 * leave it alone: as the editor takes the focus, again every minute, and no
 * more once the focus leaves it and what waited is saved, or it goes.
 * Spread the handlers on the element around the editor.
 */
export function useEditingReport(kind: Kind, id: number, saved: () => Promise<unknown> = () => Promise.resolve()) {
  const on = useRef(false);
  const savedRef = useRef(saved);
  useEffect(() => {
    savedRef.current = saved;
  });
  useEffect(() => {
    const timer = window.setInterval(() => {
      if (on.current) tell(kind, id, true);
    }, AGAIN);
    return () => {
      window.clearInterval(timer);
      if (on.current) tell(kind, id, false);
    };
  }, [kind, id]);
  return {
    onFocus: () => {
      if (on.current) return;
      on.current = true;
      tell(kind, id, true);
    },
    onBlur: (e: FocusEvent<HTMLElement>) => {
      if (e.relatedTarget instanceof Node && e.currentTarget.contains(e.relatedTarget)) return;
      on.current = false;
      void savedRef.current().finally(() => {
        if (!on.current) tell(kind, id, false);
      });
    },
  };
}
