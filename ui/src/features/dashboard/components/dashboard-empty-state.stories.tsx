import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { DashboardEmptyState } from "@/features/dashboard/components/dashboard-empty-state.tsx";
import { m } from "@/paraglide/messages.js";

const meta = preview.meta({
  component: DashboardEmptyState,
  args: { canList: true, canCreate: true, onCreate: fn() },
});

// No repository yet: the button leads to the page that creates the first one.
export const NoRepositories = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await expect(canvas.getByText(m.repositoriesEmpty())).toBeVisible();
    await userEvent.click(canvas.getByRole("button", { name: m.repositoryNew() }));
    await expect(args.onCreate).toHaveBeenCalledOnce();
  },
});

// An actor that may not create a repository gets no button.
export const NoRepositoriesReadOnly = meta.story({
  args: { canCreate: false },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.repositoriesEmpty())).toBeVisible();
    await expect(canvas.queryByRole("button")).not.toBeInTheDocument();
  },
});

// An actor that may not read repositories is welcomed.
export const Welcome = meta.story({
  args: { canList: false, canCreate: false },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.welcome())).toBeVisible();
    await expect(canvas.queryByRole("button")).not.toBeInTheDocument();
  },
});

// The welcome in German.
export const WelcomeGerman = meta.story({
  args: { canList: false, canCreate: false },
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.welcome({}, { locale: "de" }))).toBeVisible();
  },
});
