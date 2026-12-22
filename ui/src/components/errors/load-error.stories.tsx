import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router";
import { useState } from "react";
import { expect, fn, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { LoadError, LoadErrorWindow } from "@/components/errors/load-error.tsx";
import { m } from "@/paraglide/messages.js";

import type { ErrorRouteComponent } from "@tanstack/react-router";

const text = { loaded: "The page." };

// The route's loader, which fails by default.
const load = fn<() => Promise<void>>();

// A page whose loader fails, in a router of its own, which shows the error.
function FailedPage({ error }: { error: ErrorRouteComponent }) {
  const [router] = useState(() =>
    createRouter({
      routeTree: createRootRoute({
        loader: async () => load(),
        component: () => <p>{text.loaded}</p>,
        errorComponent: error,
      }),
      history: createMemoryHistory({ initialEntries: ["/"] }),
    }),
  );
  return <RouterProvider router={router as never} />;
}

const meta = preview.meta({
  component: LoadError,
  render: () => <FailedPage error={LoadError} />,
  beforeEach: () => {
    load.mockReset();
    load.mockRejectedValue(new Error("The API failed."));
  },
});

// Try again loads the page again, which shows once that works.
export const InFrame = meta.story({
  play: async ({ canvas, userEvent }) => {
    await expect(
      await canvas.findByRole("heading", { level: 1, name: m.loadFailed() }),
    ).toBeVisible();

    load.mockResolvedValue();
    await userEvent.click(canvas.getByRole("button", { name: m.tryAgain() }));

    await waitFor(async () => {
      await expect(canvas.getByText(text.loaded)).toBeVisible();
    });
    await expect(canvas.queryByRole("alert")).not.toBeInTheDocument();
  },
});

// Outside the app's frame: a card in the middle of the window.
export const InWindow = meta.story({
  parameters: { layout: "fullscreen" },
  render: () => <FailedPage error={LoadErrorWindow} />,
  play: async ({ canvas }) => {
    await expect(
      await canvas.findByRole("heading", { level: 1, name: m.loadFailed() }),
    ).toBeVisible();
    await expect(canvas.getByRole("main")).toBeVisible();
  },
});

export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.loadFailed({}, { locale: "de" }))).toBeVisible();
  },
});
