import { useEffect, useRef } from "react";

import type { PressEvent } from "react-aria-components";

// How long the pointer rests on an element before it preloads, so that a pointer that only crosses
// it loads nothing: the delay of TanStack's <Link>, the router's defaultPreloadDelay, which
// src/app/router.tsx leaves at its default.
const hoverDelay = 50;

// The handlers that call preload on the user's intent to press a React Aria link or button: once the
// pointer rests on it, it's focused, or a touch starts on it. Each of these calls it again, so
// preload has to load only once itself. For the route of a link, use useRoutePreload
// (use-route-preload.ts); for a button that opens an editor, EditorButton
// (@/components/editor-button/editor-button.tsx).
export function usePreloadIntent(preload: () => void) {
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  // An element that unmounts while the pointer rests on it preloads nothing.
  useEffect(
    () => () => {
      clearTimeout(timer.current);
    },
    [],
  );

  return {
    onHoverStart: () => {
      clearTimeout(timer.current);
      timer.current = setTimeout(preload, hoverDelay);
    },
    onHoverEnd: () => {
      clearTimeout(timer.current);
    },
    onFocus: () => {
      preload();
    },
    // A touch has no hover: it preloads as it starts, before the press ends.
    onPressStart: (event: PressEvent) => {
      if (event.pointerType === "touch") {
        preload();
      }
    },
  };
}
