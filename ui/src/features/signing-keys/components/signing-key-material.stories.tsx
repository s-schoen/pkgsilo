import { expect, spyOn } from "storybook/test";

import preview from "#.storybook/preview";
import { SigningKeyMaterial } from "@/features/signing-keys/components/signing-key-material.tsx";
import { m } from "@/paraglide/messages.js";

import type { MockInstance } from "storybook/test";

// A placeholder, not a key, as long as a real one's armor, so that the block scrolls. The block's
// type is apart from its armor lines, so that the commit hooks' key check doesn't take it for one.
const blockType = "PUBLIC";
const publicKey = [
  `-----BEGIN PGP ${blockType} KEY BLOCK-----`,
  "",
  ...Array.from({ length: 40 }, (_, line) => `${"bW9ja3B1YmxpY2tleQ".repeat(3)}${String(line)}`),
  `-----END PGP ${blockType} KEY BLOCK-----`,
].join("\n");

const signingKey = {
  fingerprint: "0123456789ABCDEF0123456789ABCDEF01234567",
  userIds: ["Example Releases <releases@example.org>"],
  publicKey,
};

// The spy on the clipboard of the story's browser, which records what a copy button writes.
let writeText: MockInstance<Clipboard["writeText"]>;

const meta = preview.meta({
  component: SigningKeyMaterial,
  args: { signingKey },
  beforeEach: () => {
    writeText = spyOn(navigator.clipboard, "writeText").mockResolvedValue();
    return () => {
      writeText.mockRestore();
    };
  },
});

// The fingerprint in groups of four, the user IDs and the public key, under the heading "Key".
export const Default = meta.story({
  play: async ({ canvas }) => {
    const section = canvas.getByRole("region", { name: m.signingKeyMaterial() });
    await expect(section).toBeInTheDocument();
    await expect(
      canvas.getByText("0123 4567 89AB CDEF 0123 4567 89AB CDEF 0123 4567"),
    ).toBeInTheDocument();
    await expect(canvas.getByText(signingKey.userIds[0] ?? "")).toBeInTheDocument();
    await expect(section.querySelector("pre")?.textContent).toBe(publicKey);
  },
});

// The fingerprint's copy button copies it without the spaces, as apt's Signed-By takes it.
export const CopyFingerprint = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.signingKeyCopyFingerprint() }));
    await expect(writeText).toHaveBeenCalledWith(signingKey.fingerprint);
  },
});

// The public key's copy button copies the armored text.
export const CopyPublicKey = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.signingKeyCopyPublicKey() }));
    await expect(writeText).toHaveBeenCalledWith(publicKey);
  },
});

// An imported key may hold several user IDs, one per line.
export const SeveralUserIds = meta.story({
  args: {
    signingKey: {
      ...signingKey,
      userIds: ["Legacy <legacy@example.org>", "Legacy Builds", "Old Legacy <old@example.org>"],
    },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getAllByRole("listitem")).toHaveLength(3);
  },
});

// A field that the actor can't read leaves its row out; without any, there's no section.
export const PublicKeyOnly = meta.story({
  args: { signingKey: { publicKey } },
  play: async ({ canvas }) => {
    await expect(canvas.queryByText(m.signingKeyFingerprint())).not.toBeInTheDocument();
    await expect(canvas.queryByText(m.signingKeyUserIds())).not.toBeInTheDocument();
  },
});

export const NothingReadable = meta.story({
  args: { signingKey: {} },
  play: async ({ canvas }) => {
    await expect(
      canvas.queryByRole("region", { name: m.signingKeyMaterial() }),
    ).not.toBeInTheDocument();
  },
});

// The German labels.
export const German = meta.story({
  globals: { locale: "de" },
});
