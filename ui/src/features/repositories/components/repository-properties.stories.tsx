// Only the package root exports RouterProvider.
import { RouterProvider } from "react-aria-components";
import { expect, fn, within } from "storybook/test";

import preview from "#.storybook/preview";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { getListSigningKeysMockHandler } from "@/api/gen/client/signing-keys/signing-keys.msw.ts";
import { RepositoryProperties } from "@/features/repositories/components/repository-properties.tsx";
import { m } from "@/paraglide/messages.js";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

const hour = 60 * 60 * 1000;

const ada = {
  id: "00000000-0000-4000-8000-000000000002",
  username: "ada",
  displayName: "Ada Lovelace",
};

const releases = {
  id: "00000000-0000-4000-8000-000000000601",
  name: "releases",
  fingerprint: "0123456789ABCDEF0123456789ABCDEF01234567",
};

const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  format: "deb",
  signingKeyId: releases.id,
  createdBy: ada.id,
  createdAt: new Date(Date.now() - 48 * hour).toISOString(),
  updatedBy: ada.id,
  updatedAt: new Date(Date.now() - 3 * hour).toISOString(),
};

// The router that React Aria's links navigate through, as root-layout.tsx provides it.
const navigate = fn();

// The value of the row with this label.
function property(canvasElement: HTMLElement, label: string) {
  const term = within(canvasElement)
    .getAllByRole("term")
    .find((element) => element.textContent === label);
  const row = term?.parentElement;
  if (row === undefined || row === null) {
    throw new Error(`no row for ${label}`);
  }
  return within(row).getByRole("definition");
}

const meta = preview.meta({
  component: RepositoryProperties,
  args: { repository: internal },
  beforeEach: ({ msw }) => {
    msw.use(
      getListIdentitiesMockHandler({
        data: [ada],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
      getListSigningKeysMockHandler({
        data: [releases],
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

// A signed deb repository: its key's name links to the key's page.
export const Signed = meta.story({
  play: async ({ canvas, canvasElement }) => {
    await expect(canvas.getByText(m.repositoryFormatDeb())).toBeInTheDocument();
    const signingKey = property(canvasElement, m.repositorySigningKey());
    await expect(await within(signingKey).findByRole("link", { name: "releases" })).toHaveAttribute(
      "href",
      `/signing-keys/${releases.id}`,
    );
    await expect(await canvas.findAllByRole("link", { name: ada.displayName })).toHaveLength(2);
  },
});

// An unsigned repository says so.
export const Unsigned = meta.story({
  args: { repository: { ...internal, signingKeyId: null } },
  play: async ({ canvasElement }) => {
    await expect(property(canvasElement, m.repositorySigningKey())).toHaveTextContent(
      m.repositoryUnsigned(),
    );
  },
});

// A key that the actor can't read is hidden, not unsigned.
export const HiddenKey = meta.story({
  args: {
    repository: { ...internal, signingKeyId: "00000000-0000-4000-8000-000000000699" },
  },
  play: async ({ canvasElement }) => {
    const signingKey = property(canvasElement, m.repositorySigningKey());
    await expect(await within(signingKey).findByText(m.signingKeyHidden())).toBeInTheDocument();
    await expect(signingKey).not.toHaveTextContent(m.repositoryUnsigned());
  },
});

// A field that the actor can't read leaves its row out, the signing key's too.
export const FewFieldsReadable = meta.story({
  args: { repository: { id: internal.id, format: "rpm" } },
  play: async ({ canvas }) => {
    await expect(canvas.getAllByRole("term")).toHaveLength(1);
  },
});

// The German labels.
export const German = meta.story({
  globals: { locale: "de" },
});
