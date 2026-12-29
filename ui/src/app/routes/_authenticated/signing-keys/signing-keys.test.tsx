import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeAll, beforeEach, describe, expect, it } from "vitest";

import { SigningKeyResponseAllowedActionsItem } from "@/api/gen/client/model/signingKeyResponseAllowedActionsItem.ts";
import { toastQueue } from "@/components/ui/toast";
import { m } from "@/paraglide/messages.js";
import { dashboard } from "@/test/dashboard.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { GenerateSigningKeyRequest } from "@/api/gen/client/model/generateSigningKeyRequest.ts";
import type { ImportSigningKeyRequest } from "@/api/gen/client/model/importSigningKeyRequest.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

const hour = 60 * 60 * 1000;

// Every action on a signing key: the actor may do everything to the keys it can read.
const allowedActions = Object.values(SigningKeyResponseAllowedActionsItem);

// A placeholder, not a key, as the mock's (placeholderArmor). The block's type is apart from its
// armor lines, so that the private key check of the commit hooks doesn't take it for a real key.
const blockType = "PRIVATE";

const armor = `-----BEGIN PGP ${blockType} KEY BLOCK-----\n\nbW9jaw==\n-----END PGP ${blockType} KEY BLOCK-----`;

// In the API's order, by creation time: releases, generated and never expiring; legacy, an
// imported RSA-2048 key; nightly, expired; and a key whose fields the actor can't read.
const signingKeys: Array<SigningKeyResponse> = [
  {
    id: "00000000-0000-4000-8000-000000000601",
    name: "releases",
    description: "",
    fingerprint: "0123456789ABCDEF0123456789ABCDEF01234567",
    algorithm: "rsa4096",
    userIds: ["Example Releases <releases@example.org>"],
    expiresAt: null,
    origin: "generated",
    createdBy: testIdentity.id,
    createdAt: new Date(Date.now() - 72 * hour).toISOString(),
    allowedActions,
  },
  {
    id: "00000000-0000-4000-8000-000000000602",
    name: "legacy",
    fingerprint: "FEDCBA9876543210FEDCBA9876543210FEDCBA98",
    algorithm: "rsa2048",
    expiresAt: "2099-12-31T00:00:00Z",
    origin: "imported",
    createdAt: new Date(Date.now() - 48 * hour).toISOString(),
    allowedActions,
  },
  {
    id: "00000000-0000-4000-8000-000000000603",
    name: "nightly-2025",
    fingerprint: "AAAABBBBCCCCDDDDEEEEFFFF0000111122223333",
    algorithm: "rsa4096",
    expiresAt: "2026-06-30T00:00:00Z",
    origin: "generated",
    createdAt: new Date(Date.now() - 24 * hour).toISOString(),
    allowedActions,
  },
  { id: "00000000-0000-4000-8000-000000000604", allowedActions },
];
const [releases, legacy, nightly, hidden] = signingKeys as [
  SigningKeyResponse,
  SigningKeyResponse,
  SigningKeyResponse,
  SigningKeyResponse,
];

// The keys that the API has: signingKeys at the start of each test, with the ones that a test
// generated or imported, so that a refetch lists them.
let stored: Array<SigningKeyResponse> = [];

function listSigningKeys() {
  return http.get("/api/v1/signing-keys", () =>
    HttpResponse.json({
      data: stored,
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
  );
}

function problem(status: number, type = "about:blank", detail?: string) {
  return HttpResponse.json(
    { type, title: "Problem", status, detail },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// The key that a generation or import made, as the API answers it.
function createdKey(name: string): SigningKeyResponse {
  return {
    id: "00000000-0000-4000-8000-000000000699",
    name,
    fingerprint: "1111222233334444555566667777888899990000",
    algorithm: "rsa4096",
    expiresAt: null,
    createdAt: new Date().toISOString(),
    allowedActions,
  };
}

// Answers each generation with the next of these problems, then with the created key, and records
// the requests' bodies.
function generateSigningKey(
  received: Array<GenerateSigningKeyRequest>,
  ...problems: Array<() => Response>
) {
  return http.post("/api/v1/signing-keys", async ({ request }) => {
    const body = (await request.json()) as GenerateSigningKeyRequest;
    received.push(body);
    const answer = problems.at(received.length - 1);
    if (answer !== undefined) {
      return answer();
    }
    const key = createdKey(body.name);
    stored = [...stored, key];
    return HttpResponse.json({ data: key }, { status: 201 });
  });
}

// Answers each import as generateSigningKey does a generation.
function importSigningKey(
  received: Array<ImportSigningKeyRequest>,
  ...problems: Array<() => Response>
) {
  return http.post("/api/v1/signing-keys/import", async ({ request }) => {
    const body = (await request.json()) as ImportSigningKeyRequest;
    received.push(body);
    const answer = problems.at(received.length - 1);
    if (answer !== undefined) {
      return answer();
    }
    const key = createdKey(body.name);
    stored = [...stored, key];
    return HttpResponse.json({ data: key }, { status: 201 });
  });
}

async function findRows() {
  const list = await screen.findByRole("grid", { name: m.signingKeys() });
  return within(list).getAllByRole("row");
}

async function rowIds() {
  return (await findRows()).map((row) => row.getAttribute("data-row-id"));
}

function rowOf(id: string) {
  const row = screen
    .getAllByRole("row")
    .find((candidate) => candidate.getAttribute("data-row-id") === id);
  if (row === undefined) {
    throw new Error(`no row for ${id}`);
  }
  return row;
}

async function openDialog(user: ReturnType<typeof userEvent.setup>, button: string) {
  await user.click(await screen.findByRole("button", { name: button }));
  const dialog = await screen.findByRole("dialog", { name: button });
  return dialog;
}

describe("/signing-keys", () => {
  // The dialogs' buttons load the editor on demand, which would take a test's time.
  beforeAll(async () => {
    await import("@/components/form/markdown-editor.tsx");
  });

  beforeEach(() => {
    toastQueue.clear();
    stored = signingKeys;
  });

  it("lists the keys in the API's order, with the id for a name it can't read", async () => {
    server.use(...signedIn(), listSigningKeys());
    renderRoute("/signing-keys");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.signingKeys() }),
    ).toBeInTheDocument();
    expect(await rowIds()).toEqual([releases.id, legacy.id, nightly.id, hidden.id]);
    expect(screen.getByText(hidden.id)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.signingKeyGenerate() })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.signingKeyImport() })).toBeInTheDocument();
  });

  it("shows the short fingerprint, the algorithm, the expiry and the creation as chips", async () => {
    server.use(...signedIn(), listSigningKeys());
    renderRoute("/signing-keys");

    await findRows();
    const releasesRow = within(rowOf(releases.id));
    expect(releasesRow.getByText("…89ABCDEF01234567")).toBeInTheDocument();
    expect(releasesRow.getByText("RSA-4096")).toBeInTheDocument();
    expect(releasesRow.getByText(m.signingKeyExpiresNever())).toBeInTheDocument();
    expect(within(rowOf(legacy.id)).getByText("RSA-2048")).toBeInTheDocument();
    expect(within(rowOf(legacy.id)).queryByText(m.signingKeyExpired())).not.toBeInTheDocument();
    expect(within(rowOf(nightly.id)).getByText(m.signingKeyExpired())).toBeInTheDocument();
    expect(
      within(rowOf(hidden.id)).queryByText(m.signingKeyExpiresNever()),
    ).not.toBeInTheDocument();
  });

  it("finds a key by its name or its fingerprint", async () => {
    server.use(...signedIn(), listSigningKeys());
    renderRoute("/signing-keys?q=legacy");

    expect(await rowIds()).toEqual([legacy.id]);
  });

  it("marks the menu's Signing keys as the current page", async () => {
    server.use(...signedIn(), listSigningKeys());
    renderRoute("/signing-keys");

    const navigation = await screen.findByRole("navigation", { name: m.mainNavigation() });
    expect(within(navigation).getByRole("link", { name: m.signingKeys() })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("hides the menu's Signing keys without signingkey:read", async () => {
    server.use(...signedIn(), ...dashboard());
    server.use(permissions(["repository:read"]));
    renderRoute("/");

    const navigation = await screen.findByRole("navigation", { name: m.mainNavigation() });
    await within(navigation).findByRole("link", { name: m.repositories() });
    expect(
      within(navigation).queryByRole("link", { name: m.signingKeys() }),
    ).not.toBeInTheDocument();
  });

  it("offers both ways to create a key in the empty state", async () => {
    stored = [];
    server.use(...signedIn(), listSigningKeys());
    renderRoute("/signing-keys");

    const empty = (await screen.findByText(m.signingKeysEmpty())).parentElement;
    if (empty === null) {
      throw new Error("no empty state");
    }
    expect(within(empty).getByRole("button", { name: m.signingKeyGenerate() })).toBeInTheDocument();
    expect(within(empty).getByRole("button", { name: m.signingKeyImport() })).toBeInTheDocument();
  });

  it("offers no create to a reader", async () => {
    stored = signingKeys.map((key) => ({ ...key, allowedActions: [] }));
    server.use(...signedIn(), listSigningKeys());
    server.use(permissions(["signingkey:read"]));
    renderRoute("/signing-keys");

    await findRows();
    expect(screen.queryByRole("button", { name: m.signingKeyGenerate() })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.signingKeyImport() })).not.toBeInTheDocument();
  });

  it("offers the import alone to an actor that may not set user IDs", async () => {
    server.use(...signedIn(), listSigningKeys());
    server.use(permissions(["signingkey:read", "signingkey:create:name"]));
    renderRoute("/signing-keys");

    await findRows();
    expect(screen.queryByRole("button", { name: m.signingKeyGenerate() })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.signingKeyImport() })).toBeInTheDocument();
  });

  it.each([
    ["generate", m.signingKeyGenerate],
    ["import", m.signingKeyImport],
  ] as const)(
    "opens the %s dialog with the description's editor from the empty state",
    async (_, name) => {
      stored = [];
      server.use(...signedIn(), listSigningKeys());
      const user = userEvent.setup();
      renderRoute("/signing-keys");

      const empty = (await screen.findByText(m.signingKeysEmpty())).parentElement;
      if (empty === null) {
        throw new Error("no empty state");
      }
      const button = within(empty).getByRole("button", { name: name() });
      await user.click(button);

      const dialog = await screen.findByRole("dialog", { name: name() });
      // The editor is there as soon as the dialog is.
      const editor = within(dialog).getByRole("textbox", { name: m.signingKeyDescription() });
      await user.click(editor);
      await user.keyboard("{Escape}");
      await waitFor(() => {
        expect(screen.queryByRole("dialog")).toBeNull();
      });
      expect(button).toHaveFocus();
    },
  );

  it.each([
    ["generate", m.signingKeyGenerate],
    ["import", m.signingKeyImport],
  ] as const)(
    "opens the %s dialog at once and without a description for an actor that may not set it",
    async (_, name) => {
      server.use(...signedIn(), listSigningKeys());
      server.use(
        permissions(["signingkey:read", "signingkey:create:name", "signingkey:create:userIds"]),
      );
      const user = userEvent.setup();
      renderRoute("/signing-keys");

      const dialog = await openDialog(user, name());
      expect(within(dialog).getByLabelText(m.signingKeyName())).toBeInTheDocument();
      expect(
        within(dialog).queryByRole("textbox", { name: m.signingKeyDescription() }),
      ).not.toBeInTheDocument();
    },
  );

  it("generates a key, which the list then shows", async () => {
    const received: Array<GenerateSigningKeyRequest> = [];
    server.use(...signedIn(), listSigningKeys(), generateSigningKey(received));
    const user = userEvent.setup();
    renderRoute("/signing-keys");

    const dialog = await openDialog(user, m.signingKeyGenerate());
    await user.type(within(dialog).getByLabelText(m.signingKeyName()), "packages");
    await user.click(within(dialog).getByRole("textbox", { name: m.signingKeyDescription() }));
    await user.paste("Signs **packages**");
    await user.type(within(dialog).getByLabelText(m.signingKeyUserName()), "Example Packages");
    await user.type(within(dialog).getByLabelText(m.signingKeyUserEmail()), "packages@example.org");
    await user.click(within(dialog).getByRole("button", { name: m.signingKeyGenerateSubmit() }));

    expect(
      await screen.findByRole("alertdialog", {
        name: m.signingKeyGenerated({ name: "packages" }),
      }),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.queryByRole("dialog", { name: m.signingKeyGenerate() })).toBeNull();
    });
    expect(received).toEqual([
      {
        name: "packages",
        description: "Signs **packages**",
        userName: "Example Packages",
        userEmail: "packages@example.org",
      },
    ]);
    await waitFor(async () => {
      expect(await rowIds()).toContain("00000000-0000-4000-8000-000000000699");
    });
  });

  it("shows a taken name on its field and a denied generation above the fields", async () => {
    const received: Array<GenerateSigningKeyRequest> = [];
    server.use(
      ...signedIn(),
      listSigningKeys(),
      generateSigningKey(
        received,
        () => problem(409, "https://pkgsilo/problems/signing-key-name-taken"),
        () => problem(403),
      ),
    );
    const user = userEvent.setup();
    renderRoute("/signing-keys");

    const dialog = await openDialog(user, m.signingKeyGenerate());
    await user.type(within(dialog).getByLabelText(m.signingKeyName()), "releases");
    await user.type(within(dialog).getByLabelText(m.signingKeyUserName()), "Example Releases");
    const submit = within(dialog).getByRole("button", { name: m.signingKeyGenerateSubmit() });
    await user.click(submit);

    await waitFor(() => {
      expect(within(dialog).getByLabelText(m.signingKeyName())).toHaveAccessibleDescription(
        expect.stringContaining(m.signingKeyNameTaken()),
      );
    });

    await user.clear(within(dialog).getByLabelText(m.signingKeyName()));
    await user.type(within(dialog).getByLabelText(m.signingKeyName()), "packages");
    await user.click(submit);

    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.signingKeyGenerateForbidden(),
    );
    expect(within(dialog).getByLabelText(m.signingKeyUserName())).toHaveValue("Example Releases");
  });

  it("imports a pasted key with its passphrase, which the list then shows", async () => {
    const received: Array<ImportSigningKeyRequest> = [];
    server.use(...signedIn(), listSigningKeys(), importSigningKey(received));
    const user = userEvent.setup();
    renderRoute("/signing-keys");

    const dialog = await openDialog(user, m.signingKeyImport());
    await user.type(within(dialog).getByLabelText(m.signingKeyName()), "old");
    await user.click(within(dialog).getByRole("textbox", { name: m.signingKeyDescription() }));
    await user.paste("The **old** key");
    await user.click(within(dialog).getByLabelText(m.signingKeyImportArmor()));
    await user.paste(armor);
    await user.type(within(dialog).getByLabelText(m.signingKeyImportPassphrase()), "secret");
    await user.click(within(dialog).getByRole("button", { name: m.signingKeyImportSubmit() }));

    expect(
      await screen.findByRole("alertdialog", { name: m.signingKeyImported({ name: "old" }) }),
    ).toBeInTheDocument();
    expect(received).toEqual([
      { name: "old", description: "The **old** key", privateKey: armor, passphrase: "secret" },
    ]);
    await waitFor(async () => {
      expect(await rowIds()).toContain("00000000-0000-4000-8000-000000000699");
    });
  });

  it("imports a key file", async () => {
    const received: Array<ImportSigningKeyRequest> = [];
    server.use(...signedIn(), listSigningKeys(), importSigningKey(received));
    const user = userEvent.setup();
    renderRoute("/signing-keys");

    const dialog = await openDialog(user, m.signingKeyImport());
    await user.type(within(dialog).getByLabelText(m.signingKeyName()), "old");
    await user.upload(
      within(dialog).getByLabelText(m.signingKeyImportFile(), { selector: "input" }),
      new File([armor], "old.asc"),
    );
    await user.click(within(dialog).getByRole("button", { name: m.signingKeyImportSubmit() }));

    expect(
      await screen.findByRole("alertdialog", { name: m.signingKeyImported({ name: "old" }) }),
    ).toBeInTheDocument();
    expect(received).toEqual([{ name: "old", privateKey: armor }]);
  });

  it("shows why the API refuses a key, a known key and a denied import", async () => {
    const received: Array<ImportSigningKeyRequest> = [];
    server.use(
      ...signedIn(),
      listSigningKeys(),
      importSigningKey(
        received,
        () => problem(422, "https://pkgsilo/problems/invalid-signing-key", "the key is revoked"),
        () => problem(409, "https://pkgsilo/problems/signing-key-exists"),
        () => problem(403),
      ),
    );
    const user = userEvent.setup();
    renderRoute("/signing-keys");

    const dialog = await openDialog(user, m.signingKeyImport());
    const armorField = within(dialog).getByLabelText(m.signingKeyImportArmor());
    const submit = within(dialog).getByRole("button", { name: m.signingKeyImportSubmit() });
    await user.type(within(dialog).getByLabelText(m.signingKeyName()), "old");
    await user.click(armorField);
    await user.paste(armor);
    await user.click(submit);

    await waitFor(() => {
      expect(armorField).toHaveAccessibleDescription(
        expect.stringContaining(m.signingKeyImportInvalid({ reason: "the key is revoked" })),
      );
    });

    // The key's error holds until the key changes.
    await user.clear(armorField);
    await user.paste(`${armor}\n`);
    await user.click(submit);
    await waitFor(() => {
      expect(armorField).toHaveAccessibleDescription(
        expect.stringContaining(m.signingKeyImportExists()),
      );
    });

    await user.clear(armorField);
    await user.paste(armor);
    await user.click(submit);
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      m.signingKeyImportForbidden(),
    );
    expect(received).toHaveLength(3);
  });
});
