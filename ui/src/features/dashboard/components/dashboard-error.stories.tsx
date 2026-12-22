import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { DashboardError } from "@/features/dashboard/components/dashboard-error.tsx";
import { m } from "@/paraglide/messages.js";

const meta = preview.meta({
  component: DashboardError,
  args: { isRetrying: false, onRetry: fn() },
});

// The dashboard couldn't be loaded: the button loads it again.
export const Failed = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await expect(canvas.getByRole("alert")).toHaveTextContent(m.dashboardFailed());
    await userEvent.click(canvas.getByRole("button", { name: m.tryAgain() }));
    await expect(args.onRetry).toHaveBeenCalledOnce();
  },
});

// While it loads again, the button takes no press.
export const Retrying = meta.story({
  args: { isRetrying: true },
  play: async ({ args, canvas, userEvent }) => {
    await expect(canvas.getByText(m.dashboardFailed())).toBeVisible();
    await userEvent.click(canvas.getByRole("button"));
    await expect(args.onRetry).not.toHaveBeenCalled();
  },
});

// The texts in German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.dashboardFailed({}, { locale: "de" }))).toBeVisible();
    await expect(
      canvas.getByRole("button", { name: m.tryAgain({}, { locale: "de" }) }),
    ).toBeVisible();
  },
});
