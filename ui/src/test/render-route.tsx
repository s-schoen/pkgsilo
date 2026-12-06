import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render } from "@testing-library/react";

import { AppProviders } from "@/app/app-providers.tsx";
import { createAppRouter } from "@/app/router.tsx";
import { createTestClients } from "@/test/clients.ts";

import type { RouterContext } from "@/app/routes/__root.tsx";

// Renders the whole app at path, with the routes of src/app/routes, as the browser would. A test
// file that imports this module imports every route with its component, since the tests don't split
// the routes into chunks (vite.config.ts): so the code loads before the tests, under no test's
// timeout. The loaders still fetch asynchronously, so find the page with a findBy query. A test of
// how the app's own clients behave, such as how they retry, passes clients from createClients.
export function renderRoute(path: string, clients: RouterContext = createTestClients()) {
  const router = createAppRouter({
    ...clients,
    history: createMemoryHistory({ initialEntries: [path] }),
  });
  const result = render(
    <AppProviders clients={clients}>
      <RouterProvider router={router} />
    </AppProviders>,
  );
  return { ...result, router };
}
