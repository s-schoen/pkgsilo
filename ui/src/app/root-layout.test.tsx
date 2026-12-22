import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { AppProviders } from "@/app/app-providers.tsx";
import { RootLayout } from "@/app/root-layout.tsx";
import { Link } from "@/components/ui/link";
import { createTestClients } from "@/test/clients.ts";
import { routeHref } from "@/utils/route-href.ts";

const href = routeHref(
  "/repositories/$id",
  { id: "a b" },
  { tab: "packages", publication: "unpublished" },
);

// A page with a React Aria link to href, and the route that it leads to.
function renderLink() {
  const rootRoute = createRootRoute({ component: RootLayout });
  const routeTree = rootRoute.addChildren([
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/",
      component: () => <Link href={href}>Unpublished</Link>,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/repositories/$id",
      component: () => "Repository",
    }),
  ]);
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
  render(
    <AppProviders clients={createTestClients()}>
      {/* The registered router is the app's, whose routes this one lacks. */}
      <RouterProvider router={router as never} />
    </AppProviders>,
  );
  return router;
}

describe("RootLayout", () => {
  it("follows a React Aria link with search params", async () => {
    const user = userEvent.setup();
    const router = renderLink();

    const link = await screen.findByRole("link", { name: "Unpublished" });
    expect(link).toHaveAttribute(
      "href",
      "/repositories/a%20b?tab=packages&publication=unpublished",
    );
    await user.click(link);

    expect(await screen.findByText("Repository")).toBeInTheDocument();
    expect(router.state.location.search).toEqual({ tab: "packages", publication: "unpublished" });
    expect(router.state.matches.at(-1)?.params).toEqual({ id: "a b" });
  });
});
