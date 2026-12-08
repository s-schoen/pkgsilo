// Only the package root exports RouterProvider.
import { RouterProvider } from "react-aria-components";
import { expect, fn } from "storybook/test";

import preview from "#.storybook/preview";
import { getListSigningKeysMockHandler } from "@/api/gen/client/signing-keys/signing-keys.msw.ts";
import { SigningKeyReference } from "@/features/signing-keys/components/signing-key-reference.tsx";
import { m } from "@/paraglide/messages.js";

import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

const releases: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000601",
  name: "releases",
  fingerprint: "0123456789ABCDEF0123456789ABCDEF01234567",
};

// The router that React Aria's links navigate through, as root-layout.tsx provides it.
const navigate = fn();

const meta = preview.meta({
  component: SigningKeyReference,
  args: { id: releases.id },
  beforeEach: ({ msw }) => {
    msw.use(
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

// A key that the actor may read: its name links to its page, with its fingerprint's last 16 hex
// digits after it.
export const Readable = meta.story({
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole("link", { name: "releases" })).toHaveAttribute(
      "href",
      `/signing-keys/${releases.id}`,
    );
    await expect(canvas.getByText("…89ABCDEF01234567")).toBeInTheDocument();
  },
});

// A key of which the actor reads only the id shows the id, without the fingerprint.
export const OnlyTheId = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      getListSigningKeysMockHandler({
        data: [{ id: releases.id }],
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    );
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByRole("link", { name: releases.id })).toBeInTheDocument();
  },
});

// A key that the actor can't read shows as hidden, without a link.
export const Hidden = meta.story({
  args: { id: "00000000-0000-4000-8000-000000000699" },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.signingKeyHidden())).toBeInTheDocument();
    await expect(canvas.queryByRole("link")).not.toBeInTheDocument();
  },
});
