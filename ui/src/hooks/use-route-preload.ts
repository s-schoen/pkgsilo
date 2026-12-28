import { createContext, use } from "react";

import { usePreloadIntent } from "@/hooks/use-preload-intent.ts";

import type { LinkProps } from "react-aria-components/Link";

// A route of the app, as React Aria's links take it in href.
type Href = NonNullable<LinkProps["href"]>;

// Loads a route's code and data before the user navigates to it: src/app/root-layout.tsx provides
// the router's preloadRoute(). Without it, as in a story, nothing preloads.
export const RoutePreloadContext = createContext<((href: Href) => void) | undefined>(undefined);

// The handlers that preload the route of a React Aria link on the user's intent: once the pointer
// rests on it, it's focused, or a touch starts on it. TanStack's <Link> does so by itself
// (defaultPreload: "intent"); React Aria's links navigate through the router, but don't preload.
// Spread them onto the link: <AriaLink {...props} {...useRoutePreload(props.href)} />.
export function useRoutePreload(href: Href) {
  const preload = use(RoutePreloadContext);
  return usePreloadIntent(() => preload?.(href));
}
