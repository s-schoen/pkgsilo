import { http, HttpResponse } from "msw";
// Only the package root exports RouterProvider.
import { RouterProvider } from "react-aria-components";
import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { LatestUploads } from "@/features/dashboard/components/latest-uploads.tsx";
import { m } from "@/paraglide/messages.js";

import type { PackageOverviewResponseLatestItem } from "@/api/gen/client/model/packageOverviewResponseLatestItem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

const ada = {
  id: "00000000-0000-4000-8000-000000000002",
  username: "ada",
  displayName: "Ada Lovelace",
};

const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  format: "deb",
};
const el9: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000402",
  name: "el9",
  format: "rpm",
};

const minute = 60 * 1000;

const hello: PackageOverviewResponseLatestItem = {
  id: "00000000-0000-4000-8000-000000000501",
  repositoryId: internal.id,
  name: "hello",
  version: "2.10-3",
  architecture: "amd64",
  createdBy: ada.id,
  createdAt: new Date(Date.now() - 5 * minute).toISOString(),
};
const nginx: PackageOverviewResponseLatestItem = {
  id: "00000000-0000-4000-8000-000000000502",
  repositoryId: el9.id,
  name: "nginx",
  version: "1:1.28.0-1.el9",
  architecture: "x86_64",
  createdBy: ada.id,
  createdAt: new Date(Date.now() - 3 * 60 * minute).toISOString(),
};

// The router that React Aria's links navigate through, as root-layout.tsx provides it.
const navigate = fn();

const meta = preview.meta({
  component: LatestUploads,
  args: { packages: [hello, nginx], repositories: [internal, el9] },
  beforeEach: ({ msw }) => {
    navigate.mockClear();
    msw.use(
      getListIdentitiesMockHandler({
        data: [ada],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    );
  },
  decorators: [
    (Story) => (
      <RouterProvider navigate={navigate}>
        <Story />
      </RouterProvider>
    ),
  ],
});

// Every field, in the order of the overview; the package's link leads to its page.
export const AllFields = meta.story({
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByRole("region", { name: m.dashboardLatestUploads() })).toBeVisible();
    await expect(await canvas.findAllByRole("link", { name: ada.displayName })).toHaveLength(2);
    const [first, second] = canvas.getAllByRole("listitem");
    await expect(first).toHaveTextContent(/hello 2\.10-3.*amd64.*internal.*Ada Lovelace.*5 min/);
    await expect(second).toHaveTextContent(/nginx 1:1\.28\.0-1\.el9.*x86_64.*el9.*Ada Lovelace/);

    await userEvent.click(canvas.getByRole("link", { name: "hello 2.10-3" }));
    await expect(navigate).toHaveBeenCalledWith(
      `/repositories/${internal.id}/packages/${hello.id}`,
      undefined,
    );
  },
});

// The keyboard opens a package too.
export const Keyboard = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.tab();
    await expect(canvas.getByRole("link", { name: "hello 2.10-3" })).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    await expect(navigate).toHaveBeenCalledWith(
      `/repositories/${internal.id}/packages/${hello.id}`,
      undefined,
    );
  },
});

// The actor may read when the packages were uploaded, but nothing else of them, nor the names of
// their repositories: the link shows the package's id.
export const HiddenFields = meta.story({
  args: {
    packages: [{ id: hello.id, repositoryId: hello.repositoryId, createdAt: hello.createdAt }],
    repositories: [{ id: internal.id }],
  },
  play: async ({ canvas }) => {
    await expect(canvas.getAllByRole("link")).toHaveLength(1);
    await expect(canvas.getByRole("link", { name: hello.id })).toBeVisible();
    await expect(canvas.queryByText(internal.id)).not.toBeInTheDocument();
    await expect(canvas.queryByText(m.identityUnknown())).not.toBeInTheDocument();
  },
});

// The identity that uploaded the package is gone, so it's unknown and links nowhere.
export const DeletedUploader = meta.story({
  args: { packages: [{ ...hello, createdBy: "00000000-0000-4000-8000-000000000099" }] },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.identityUnknown())).toBeVisible();
    await expect(canvas.getAllByRole("link")).toHaveLength(1);
  },
});

// The identities failed to load, so who uploaded the packages is left out instead of unknown.
export const MissingIdentities = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(http.get("/api/v1/identities", () => new HttpResponse(null, { status: 500 })));
  },
  play: async ({ canvas }) => {
    await expect(canvas.getAllByRole("listitem")).toHaveLength(2);
    await expect(canvas.getAllByRole("link")).toHaveLength(2);
    await expect(canvas.queryByText(m.identityUnknown())).not.toBeInTheDocument();
  },
});

// Long names wrap instead of widening the page.
export const LongNames = meta.story({
  args: {
    packages: [{ ...hello, name: "libexample-".repeat(12), version: "1.0+git".repeat(6) }],
    repositories: [{ ...internal, name: "internal-packages-".repeat(5) }],
  },
  play: async ({ canvas }) => {
    const list = canvas.getByRole("list");
    await expect(list.scrollWidth).toBeLessThanOrEqual(list.clientWidth);
  },
});

// Without packages, the section hides.
export const NoPackages = meta.story({
  args: { packages: [] },
  play: async ({ canvas }) => {
    await expect(canvas.queryByRole("region")).not.toBeInTheDocument();
  },
});

// The heading and the times in German.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(
      canvas.getByRole("heading", { name: m.dashboardLatestUploads({}, { locale: "de" }) }),
    ).toBeVisible();
  },
});
