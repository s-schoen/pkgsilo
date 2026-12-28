import { useSyncExternalStore } from "react";

function subscribe(onChange: () => void) {
  const observer = new MutationObserver(onChange);
  observer.observe(document.documentElement, { attributeFilter: ["data-color-scheme"] });
  return () => {
    observer.disconnect();
  };
}

function appliedColorScheme() {
  return document.documentElement.dataset["colorScheme"];
}

// The color scheme that <html> forces, or undefined while the page follows the operating system:
// for a component that a scheme brings along, wherever the scheme was picked (applyColorScheme).
export function useAppliedColorScheme() {
  return useSyncExternalStore(subscribe, appliedColorScheme);
}
