import { RouterProvider } from "react-aria-components";
import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { NeedsAttention } from "@/features/dashboard/components/needs-attention.tsx";
import { m } from "@/paraglide/messages.js";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

const now = new Date("2026-12-22T12:00:00Z");

const expiredKey: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000601",
  name: "release-2024",
  expiresAt: "2026-12-01T12:00:00Z",
};
const expiringKey: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000602",
  name: "partners",
  expiresAt: "2027-01-05T12:00:00Z",
};

const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  signingKeyId: expiredKey.id,
};
const el9: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000402",
  name: "el9",
  signingKeyId: expiredKey.id,
};
const partners: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000403",
  name: "partners",
  signingKeyId: expiringKey.id,
};
const thirdParty: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000404",
  name: "third-party",
  signingKeyId: null,
};
const nightly: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000405",
  name: "nightly",
  signingKeyId: null,
};

const expiredText = m.dashboardKeyExpired(
  { name: "release-2024", date: "Dec 1, 2026" },
  { locale: "en" },
);
const expiresText = m.dashboardKeyExpires(
  { name: "partners", date: "Jan 5, 2027" },
  { locale: "en" },
);

// The router that React Aria's links navigate through, as root-layout.tsx provides it.
const navigate = fn();

const meta = preview.meta({
  component: NeedsAttention,
  args: {
    repositories: [internal, el9, partners, thirdParty, nightly],
    signingKeys: [expiredKey, expiringKey],
    overview: [
      { repositoryId: internal.id, packages: 20, unpublished: 9 },
      { repositoryId: el9.id, packages: 8, unpublished: 0 },
      { repositoryId: partners.id, packages: 4, unpublished: 0 },
      { repositoryId: thirdParty.id, packages: 2, unpublished: 0 },
      { repositoryId: nightly.id, packages: 7, unpublished: 3 },
    ],
    now,
  },
  beforeEach: () => {
    navigate.mockClear();
  },
  decorators: [
    (Story) => (
      <RouterProvider navigate={navigate}>
        <Story />
      </RouterProvider>
    ),
  ],
});

// Every item, the most urgent first. Nothing is an alert or a status, which a screen reader would
// announce on every refresh.
export const AllItems = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("region", { name: m.dashboardAttention() })).toBeVisible();
    const items = canvas.getAllByRole("listitem");
    await expect(items).toHaveLength(4);
    await expect(items[0]).toHaveTextContent(expiredText);
    await expect(items[1]).toHaveTextContent(expiresText);
    await expect(items[2]).toHaveTextContent(m.dashboardUnsignedRepositories({ count: 2 }));
    await expect(items[3]).toHaveTextContent(m.dashboardUnpublishedPackages({ count: 12 }));
    await expect(canvas.queryByRole("alert")).not.toBeInTheDocument();
    await expect(canvas.queryByRole("status")).not.toBeInTheDocument();
  },
});

// An expired key names the repositories that it signs, and leads to its page.
export const ExpiredKey = meta.story({
  args: { repositories: [internal, el9], overview: [] },
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByRole("listitem")).toHaveTextContent(
      m.dashboardKeySigns({ repositories: "el9 and internal" }),
    );
    await userEvent.click(canvas.getByRole("link", { name: expiredText }));
    await expect(navigate).toHaveBeenCalledWith(`/signing-keys/${expiredKey.id}`, undefined);
  },
});

// A key that expires within 30 days.
export const ExpiringKey = meta.story({
  args: { repositories: [partners], overview: [] },
  play: async ({ canvas }) => {
    await expect(canvas.getAllByRole("listitem")).toHaveLength(1);
    await expect(canvas.getByRole("link", { name: expiresText })).toBeVisible();
  },
});

// The unsigned repositories with packages in one line, which expands to links to them.
export const UnsignedRepositories = meta.story({
  args: {
    repositories: [thirdParty, nightly],
    overview: [
      { repositoryId: thirdParty.id, packages: 2, unpublished: 0 },
      { repositoryId: nightly.id, packages: 7, unpublished: 0 },
    ],
  },
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.queryByRole("link")).not.toBeInTheDocument();
    await userEvent.click(
      canvas.getByRole("button", { name: m.dashboardUnsignedRepositories({ count: 2 }) }),
    );
    await expect(canvas.getAllByRole("link")).toHaveLength(2);
    await userEvent.click(canvas.getByRole("link", { name: "third-party" }));
    await expect(navigate).toHaveBeenCalledWith(`/repositories/${thirdParty.id}`, undefined);
  },
});

// The packages in no distribution in one line, which expands to a link per repository, to its
// Packages tab with the filter on; with the keyboard here.
export const UnpublishedPackages = meta.story({
  args: {
    repositories: [internal],
    signingKeys: [],
    overview: [{ repositoryId: internal.id, packages: 20, unpublished: 1 }],
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.tab();
    await expect(
      canvas.getByRole("button", { name: m.dashboardUnpublishedPackages({ count: 1 }) }),
    ).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    await expect(canvas.getByText(m.dashboardPackageCount({ count: 1 }))).toBeVisible();
    await userEvent.tab();
    await expect(canvas.getByRole("link", { name: "internal" })).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    await expect(navigate).toHaveBeenCalledWith(
      `/repositories/${internal.id}?tab=packages&publication=unpublished`,
      undefined,
    );
  },
});

// Long names wrap instead of widening the page.
export const LongNames = meta.story({
  args: {
    repositories: [{ ...internal, name: "internal-packages-".repeat(10) }],
    signingKeys: [{ ...expiredKey, name: "release-".repeat(20) }],
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button"));
    const [list] = canvas.getAllByRole("list");
    await expect(list.scrollWidth).toBeLessThanOrEqual(list.clientWidth);
  },
});

// The signing keys failed to load: a line says so in the place of theirs, before the other items.
export const MissingKeys = meta.story({
  args: { signingKeys: undefined },
  play: async ({ canvas }) => {
    const items = canvas.getAllByRole("listitem");
    await expect(items).toHaveLength(3);
    await expect(items[0]).toHaveTextContent(m.dashboardKeysMissing());
    await expect(canvas.queryByRole("alert")).not.toBeInTheDocument();
    await expect(canvas.queryByRole("status")).not.toBeInTheDocument();
  },
});

// Without items, the section hides.
export const NoItems = meta.story({
  args: { repositories: [internal], signingKeys: [], overview: [] },
  play: async ({ canvas }) => {
    await expect(canvas.queryByRole("region")).not.toBeInTheDocument();
  },
});

// The texts and the dates in German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(
      canvas.getByRole("link", {
        name: m.dashboardKeyExpired({ name: "release-2024", date: "01.12.2026" }, { locale: "de" }),
      }),
    ).toBeVisible();
  },
});
