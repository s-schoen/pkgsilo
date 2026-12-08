// Only the package root exports RouterProvider.
import { RouterProvider } from "react-aria-components";
import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { SigningKeyProperties } from "@/features/signing-keys/components/signing-key-properties.tsx";
import { m } from "@/paraglide/messages.js";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

const hour = 60 * 60 * 1000;

const ada = {
  id: "00000000-0000-4000-8000-000000000002",
  username: "ada",
  displayName: "Ada Lovelace",
};

const releases: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000601",
  algorithm: "rsa4096",
  expiresAt: null,
  origin: "generated",
  createdBy: ada.id,
  createdAt: new Date(Date.now() - 48 * hour).toISOString(),
  updatedBy: ada.id,
  updatedAt: new Date(Date.now() - 3 * hour).toISOString(),
};

// The router that React Aria's links navigate through, as root-layout.tsx provides it.
const navigate = fn();

const meta = preview.meta({
  component: SigningKeyProperties,
  args: { signingKey: releases },
  beforeEach: ({ msw }) => {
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

// A generated key that never expires.
export const NeverExpires = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.getByText("RSA-4096")).toBeInTheDocument();
    await expect(canvas.getByText(m.signingKeyExpiresNever())).toBeInTheDocument();
    await expect(canvas.getByText(m.signingKeyOriginGenerated())).toBeInTheDocument();
    await expect(await canvas.findAllByRole("link", { name: ada.displayName })).toHaveLength(2);
  },
});

// A key that expires shows when, relative to now.
export const Expires = meta.story({
  args: {
    signingKey: { ...releases, expiresAt: new Date(Date.now() + 30 * 24 * hour).toISOString() },
  },
  play: async ({ canvas }) => {
    // The first time is the expiry's, which comes before the creation's and the change's.
    await expect(canvas.getAllByRole("img")[0]).toHaveTextContent(/^in /);
    await expect(canvas.queryByText(m.signingKeyExpiresNever())).not.toBeInTheDocument();
    await expect(canvas.queryByText(m.signingKeyExpired())).not.toBeInTheDocument();
  },
});

// An imported key that has expired shows the Expired badge after the time.
export const ExpiredImport = meta.story({
  args: {
    signingKey: {
      ...releases,
      algorithm: "ed25519",
      origin: "imported",
      expiresAt: new Date(Date.now() - 24 * hour).toISOString(),
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.signingKeyExpired())).toBeInTheDocument();
    await expect(canvas.getByText(m.signingKeyOriginImported())).toBeInTheDocument();
    await expect(canvas.getByText("Ed25519")).toBeInTheDocument();
  },
});

// A field that the actor can't read leaves its row out.
export const FewFieldsReadable = meta.story({
  args: { signingKey: { id: releases.id, algorithm: "rsa2048" } },
  play: async ({ canvas }) => {
    await expect(canvas.getAllByRole("term")).toHaveLength(1);
  },
});

// The German labels.
export const German = meta.story({
  globals: { locale: "de" },
});
