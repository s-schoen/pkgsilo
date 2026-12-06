import { render, renderHook } from "@testing-library/react";

import { AppProviders } from "@/app/app-providers.tsx";
import { createTestClients } from "@/test/clients.ts";

import type { ReactElement, ReactNode } from "react";

// The whole app at a path renders with renderRoute from @/test/render-route, which imports every
// route: a test of a component or hook doesn't load them.

function clientsWrapper() {
  const clients = createTestClients();
  return function ClientsWrapper({ children }: { children: ReactNode }) {
    return <AppProviders clients={clients}>{children}</AppProviders>;
  };
}

// render() for a component that uses the API's hooks or the collections of TanStack DB.
export function renderWithClient(ui: ReactElement) {
  return render(ui, { wrapper: clientsWrapper() });
}

// renderHook() for a hook that uses the API's hooks or the collections of TanStack DB.
export function renderHookWithClient<Result>(hook: () => Result) {
  return renderHook(hook, { wrapper: clientsWrapper() });
}
