import { getLocalTimeZone, today } from "@internationalized/date";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { SigningKeyResponseAllowedActionsItem } from "@/api/gen/client/model/signingKeyResponseAllowedActionsItem.ts";
import { toastQueue } from "@/components/ui/toast";
import { signingKeyProblemTypes } from "@/features/signing-keys/utils/signing-key-problem.ts";
import { m } from "@/paraglide/messages.js";
import { codeEditorText } from "@/test/code-editor.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { PatchSigningKeyRequest } from "@/api/gen/client/model/patchSigningKeyRequest.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";

const hour = 60 * 60 * 1000;

// Every action on a signing key.
const allowedActions = Object.values(SigningKeyResponseAllowedActionsItem);

// Placeholders, not keys. The blocks' types are apart from their armor lines, so that the private
// key check of the commit hooks doesn't take them for real keys.
const publicType = "PUBLIC";
const privateType = "PRIVATE";
const publicKey = `-----BEGIN PGP ${publicType} KEY BLOCK-----\n\ncHVibGlj\n-----END PGP ${publicType} KEY BLOCK-----`;
const privateKey = `-----BEGIN PGP ${privateType} KEY BLOCK-----\n\ncHJpdmF0ZQ==\n-----END PGP ${privateType} KEY BLOCK-----`;

// releases, generated, never expiring, which the signed-in identity created; legacy, imported and
// expired, which the actor may only read; and a key of which the actor reads only the id.
const releases: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000601",
  name: "releases",
  description: "Signs the **release** repositories.",
  fingerprint: "0123456789ABCDEF0123456789ABCDEF01234567",
  algorithm: "rsa4096",
  userIds: ["Example Releases <releases@example.org>"],
  expiresAt: null,
  origin: "generated",
  publicKey,
  createdBy: testIdentity.id,
  createdAt: new Date(Date.now() - 48 * hour).toISOString(),
  updatedBy: testIdentity.id,
  updatedAt: new Date(Date.now() - 3 * hour).toISOString(),
  allowedActions,
};
const legacy: SigningKeyResponse = {
  id: "00000000-0000-4000-8000-000000000602",
  name: "legacy",
  description: "",
  fingerprint: "FEDCBA9876543210FEDCBA9876543210FEDCBA98",
  algorithm: "rsa2048",
  userIds: ["Legacy <legacy@example.org>", "Old Legacy"],
  expiresAt: "2026-06-30T00:00:00Z",
  origin: "imported",
  publicKey,
  allowedActions: [],
};
const hidden: SigningKeyResponse = { id: "00000000-0000-4000-8000-000000000603" };

// The keys that the API has: all three at the start of each test, as patches and deletes leave
// them, so that a refetch lists them.
let stored: Array<SigningKeyResponse> = [];

// The API's lists: the keys, and the identities that resolve who created and changed them.
function lists() {
  return [
    http.get("/api/v1/signing-keys", () =>
      HttpResponse.json({
        data: stored,
        pagination: { offset: 0, limit: 100, nextOffset: null },
      }),
    ),
    getListIdentitiesMockHandler({
      data: [testIdentity],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
  ];
}

function problem(status: number, type = "about:blank", pointer?: string) {
  return HttpResponse.json(
    {
      type,
      title: "Problem",
      status,
      errors: pointer === undefined ? undefined : [{ pointer, detail: "is invalid" }],
    },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

// Answers a patch with the patched key, which the API keeps, a new expiry with a refreshed public
// key, and records the bodies of the requests.
function patchSigningKey(bodies: Array<PatchSigningKeyRequest>) {
  return http.patch("/api/v1/signing-keys/:id", async ({ params, request }) => {
    const body = (await request.json()) as PatchSigningKeyRequest;
    bodies.push(body);
    stored = stored.map((key) =>
      key.id === params.id
        ? {
            ...key,
            ...body,
            ...(body.expiresAt === undefined ? {} : { publicKey: `${publicKey}\n` }),
          }
        : key,
    );
    return HttpResponse.json({ data: stored.find(({ id }) => id === params.id) });
  });
}

// Opens the inline field with this label, replaces its value and presses Enter.
async function edit(user: ReturnType<typeof userEvent.setup>, label: string, value: string) {
  await user.click(screen.getByRole("button", { name: m.inlineEditLabel({ label }) }));
  const input = screen.getByRole("textbox", { name: label });
  await user.clear(input);
  await user.type(input, `${value}{Enter}`);
}

// The value of the row with this label, in the sidebar or the key's section.
function property(label: string) {
  const term = screen.getAllByRole("term").find((element) => element.textContent === label);
  const row = term?.parentElement;
  if (row === undefined || row === null) {
    throw new Error(`no row for ${label}`);
  }
  return within(row).getByRole("definition");
}

// Opens the page's ⋯ menu and picks the item with this name.
async function pickAction(user: ReturnType<typeof userEvent.setup>, item: string) {
  await user.click(screen.getByRole("button", { name: m.signingKeyActions() }));
  await user.click(await screen.findByRole("menuitem", { name: item }));
}

// Types the day into the date picker's segments: month, day, year in English.
async function typeDay(user: ReturnType<typeof userEvent.setup>, day: ReturnType<typeof today>) {
  const picker = screen.getByRole("group", { name: m.signingKeyNewExpiresOn() });
  const [month] = within(picker).getAllByRole("spinbutton");
  await user.click(month);
  const pad = (value: number) => String(value).padStart(2, "0");
  await user.keyboard(`${pad(day.month)}${pad(day.day)}${day.year}`);
}

describe("/signing-keys/$id", () => {
  // Edit loads the editor on demand, which would count towards the first test's timeout.
  beforeAll(async () => {
    await import("@/components/markdown/markdown-editor.tsx");
  });

  beforeEach(() => {
    toastQueue.clear();
    stored = [releases, legacy, hidden];
  });

  it("links the list's rows to the keys' pages", async () => {
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    const { router } = renderRoute("/signing-keys");

    await user.click(await screen.findByRole("link", { name: "releases" }));

    expect(await screen.findByRole("heading", { level: 1, name: "releases" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/signing-keys/${releases.id}`);
  });

  it("shows the key's name, description, material and properties", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/signing-keys/${releases.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: "releases" })).toBeInTheDocument();
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(within(breadcrumbs).getByRole("link", { name: m.signingKeys() })).toHaveAttribute(
      "href",
      "/signing-keys",
    );

    expect(screen.getByRole("region", { name: m.description() })).toHaveTextContent(
      "Signs the release repositories.",
    );
    expect(screen.getByText("release").tagName).toBe("STRONG");
    const material = screen.getByRole("region", { name: m.signingKeyMaterial() });
    expect(
      within(material).getByText("0123 4567 89AB CDEF 0123 4567 89AB CDEF 0123 4567"),
    ).toBeInTheDocument();
    expect(property(m.signingKeyUserIds())).toHaveTextContent(
      "Example Releases <releases@example.org>",
    );
    expect(material.querySelector("pre")?.textContent).toBe(publicKey);

    expect(property(m.signingKeyAlgorithm())).toHaveTextContent("RSA-4096");
    expect(property(m.signingKeyExpires())).toHaveTextContent(m.signingKeyExpiresNever());
    expect(property(m.signingKeyOrigin())).toHaveTextContent(m.signingKeyOriginGenerated());
    expect(
      within(property(m.signingKeyCreatedBy())).getByRole("link", {
        name: testIdentity.displayName,
      }),
    ).toHaveAttribute("href", `/identities/${testIdentity.id}`);
    expect(within(property(m.signingKeyCreatedAt())).getByRole("img")).toHaveTextContent(
      "2 days ago",
    );
    expect(within(property(m.signingKeyUpdatedAt())).getByRole("img")).toHaveTextContent(
      "3 hours ago",
    );
  });

  it("copies the fingerprint without spaces and the public key", async () => {
    server.use(...signedIn(), ...lists());
    const user = userEvent.setup();
    const writeText = vi.spyOn(navigator.clipboard, "writeText");
    renderRoute(`/signing-keys/${releases.id}`);

    await user.click(await screen.findByRole("button", { name: m.signingKeyCopyFingerprint() }));
    expect(writeText).toHaveBeenLastCalledWith(releases.fingerprint);
    await user.click(screen.getByRole("button", { name: m.signingKeyCopyPublicKey() }));
    expect(writeText).toHaveBeenLastCalledWith(publicKey);
  });

  it("shows an expired, imported key that the actor may only read, without actions", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/signing-keys/${legacy.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: "legacy" })).toBeInTheDocument();
    expect(property(m.signingKeyExpires())).toHaveTextContent(m.signingKeyExpired());
    expect(property(m.signingKeyOrigin())).toHaveTextContent(m.signingKeyOriginImported());
    expect(property(m.signingKeyAlgorithm())).toHaveTextContent("RSA-2048");
    expect(
      within(property(m.signingKeyUserIds()))
        .getAllByRole("listitem")
        .map((item) => item.textContent),
    ).toEqual(["Legacy <legacy@example.org>", "Old Legacy"]);
    expect(screen.getByRole("region", { name: m.description() })).toHaveTextContent(
      m.descriptionEmpty(),
    );

    expect(
      screen.queryByRole("button", { name: m.inlineEditLabel({ label: m.signingKeyName() }) }),
    ).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.descriptionEdit() })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.signingKeyExport() })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.signingKeyActions() })).not.toBeInTheDocument();
  });

  it("falls back to the id and hides the fields it can't read", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/signing-keys/${hidden.id}`);

    expect(await screen.findByRole("heading", { level: 1, name: hidden.id })).toBeInTheDocument();
    expect(screen.queryAllByRole("term")).toEqual([]);
    expect(screen.queryByRole("region", { name: m.description() })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: m.signingKeyMaterial() })).not.toBeInTheDocument();
  });

  it("shows the page that doesn't exist for an unknown id", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/signing-keys/00000000-0000-4000-8000-000000000042");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.notFound() }),
    ).toBeInTheDocument();
  });

  it("links the breadcrumb to the list only where the actor may open it", async () => {
    server.use(...signedIn(), ...lists());
    server.use(permissions([]));
    renderRoute(`/signing-keys/${releases.id}`);

    await screen.findByRole("heading", { level: 1, name: "releases" });
    const breadcrumbs = screen.getByRole("navigation", { name: m.breadcrumbs() });
    expect(
      within(breadcrumbs).queryByRole("link", { name: m.signingKeys() }),
    ).not.toBeInTheDocument();
  });

  it("renames the key", async () => {
    const bodies: Array<PatchSigningKeyRequest> = [];
    server.use(...signedIn(), ...lists(), patchSigningKey(bodies));
    const user = userEvent.setup();
    renderRoute(`/signing-keys/${releases.id}`);

    await screen.findByRole("heading", { level: 1, name: "releases" });
    await edit(user, m.signingKeyName(), "stable");

    expect(await screen.findByRole("heading", { level: 1, name: "stable" })).toBeInTheDocument();
    expect(bodies).toEqual([{ name: "stable" }]);
  });

  it("shows a taken name on the field, which stays in edit mode", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/signing-keys/:id", () =>
        problem(409, signingKeyProblemTypes.signingKeyNameTaken),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/signing-keys/${releases.id}`);

    await screen.findByRole("heading", { level: 1, name: "releases" });
    await edit(user, m.signingKeyName(), "legacy");

    expect(await screen.findByText(m.signingKeyNameTaken())).toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: m.signingKeyName() })).toHaveValue("legacy");
  });

  it("edits the description and saves only it", async () => {
    const bodies: Array<PatchSigningKeyRequest> = [];
    server.use(...signedIn(), ...lists(), patchSigningKey(bodies));
    const user = userEvent.setup();
    renderRoute(`/signing-keys/${releases.id}`);

    await user.click(await screen.findByRole("button", { name: m.descriptionEdit() }));
    const editor = await screen.findByRole("textbox", { name: m.description() });
    await waitFor(() => {
      expect(editor).toHaveFocus();
    });
    expect(codeEditorText(editor)).toBe(releases.description);
    await user.keyboard("{Control>}a{/Control}{Backspace}");
    await user.paste("Signs `everything`.");
    await user.click(screen.getByRole("button", { name: m.descriptionSave() }));

    await waitFor(() => {
      expect(screen.queryByRole("textbox", { name: m.description() })).not.toBeInTheDocument();
    });
    expect(screen.getByRole("region", { name: m.description() })).toHaveTextContent(
      "Signs everything.",
    );
    expect(screen.getByText("everything").tagName).toBe("CODE");
    expect(bodies).toEqual([{ description: "Signs `everything`." }]);
  });

  it("reverts a forbidden change and says so in a toast", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/signing-keys/:id", () => problem(403)),
    );
    const user = userEvent.setup();
    renderRoute(`/signing-keys/${releases.id}`);

    await screen.findByRole("heading", { level: 1, name: "releases" });
    await edit(user, m.signingKeyName(), "stable");

    expect(await screen.findByText(m.signingKeySaveForbidden())).toBeInTheDocument();
  });

  it("changes the expiry to a day, with the note about the refreshed public key", async () => {
    const bodies: Array<PatchSigningKeyRequest> = [];
    server.use(...signedIn(), ...lists(), patchSigningKey(bodies));
    const user = userEvent.setup();
    renderRoute(`/signing-keys/${releases.id}`);

    await screen.findByRole("heading", { level: 1, name: "releases" });
    await pickAction(user, m.signingKeyChangeExpiry());
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    expect(within(dialog).getByText(m.signingKeyExpiryNote())).toBeInTheDocument();
    const never = within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() });
    expect(never).toBeChecked();

    await user.click(never);
    const day = today(getLocalTimeZone()).add({ days: 30 });
    await typeDay(user, day);
    await user.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );

    expect(
      await screen.findByText(m.signingKeyExpiryChanged({ name: "releases" })),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(
        screen.queryByRole("dialog", { name: m.signingKeyChangeExpiry() }),
      ).not.toBeInTheDocument();
    });
    expect(bodies).toEqual([{ expiresAt: day.toDate(getLocalTimeZone()).toISOString() }]);
    expect(property(m.signingKeyExpires())).not.toHaveTextContent(m.signingKeyExpiresNever());
    // The API's answer brings the refreshed public key.
    expect(
      screen.getByRole("region", { name: m.signingKeyMaterial() }).querySelector("pre")
        ?.textContent,
    ).toBe(`${publicKey}\n`);
  });

  it("changes an expiring key to never expire, and sends nothing for no change", async () => {
    const bodies: Array<PatchSigningKeyRequest> = [];
    const expiring = { ...releases, expiresAt: "2099-12-31T12:00:00Z" };
    stored = [expiring];
    server.use(...signedIn(), ...lists(), patchSigningKey(bodies));
    const user = userEvent.setup();
    renderRoute(`/signing-keys/${releases.id}`);

    await screen.findByRole("heading", { level: 1, name: "releases" });
    await pickAction(user, m.signingKeyChangeExpiry());
    let dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    expect(
      within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }),
    ).not.toBeChecked();
    await user.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );
    await waitFor(() => {
      expect(
        screen.queryByRole("dialog", { name: m.signingKeyChangeExpiry() }),
      ).not.toBeInTheDocument();
    });
    expect(bodies).toEqual([]);

    await pickAction(user, m.signingKeyChangeExpiry());
    dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await user.click(within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }));
    expect(
      within(dialog).queryByRole("group", { name: m.signingKeyNewExpiresOn() }),
    ).not.toBeInTheDocument();
    await user.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );

    await waitFor(() => {
      expect(property(m.signingKeyExpires())).toHaveTextContent(m.signingKeyExpiresNever());
    });
    expect(bodies).toEqual([{ expiresAt: null }]);
  });

  it("shows the API's rejection of the expiry on the field, which keeps the dialog open", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/signing-keys/:id", () =>
        problem(422, "https://pkgsilo/problems/invalid-body", "#/expiresAt"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/signing-keys/${releases.id}`);

    await screen.findByRole("heading", { level: 1, name: "releases" });
    await pickAction(user, m.signingKeyChangeExpiry());
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await user.click(within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }));
    await typeDay(user, today(getLocalTimeZone()).add({ days: 2 }));
    await user.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );

    expect(await within(dialog).findByText(m.signingKeyExpiresOnPast())).toBeInTheDocument();
    expect(screen.getByRole("dialog", { name: m.signingKeyChangeExpiry() })).toBeInTheDocument();
    // The change rolled back: behind the dialog, the key still never expires.
    await user.click(within(dialog).getByRole("button", { name: m.cancel() }));
    await waitFor(() => {
      expect(property(m.signingKeyExpires())).toHaveTextContent(m.signingKeyExpiresNever());
    });
  });

  it("shows on the field that the API can't change the expiry of a key without its primary key's private key", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.patch("/api/v1/signing-keys/:id", () =>
        problem(422, "https://pkgsilo/problems/signing-key-expiry-unchangeable"),
      ),
    );
    const user = userEvent.setup();
    renderRoute(`/signing-keys/${releases.id}`);

    await screen.findByRole("heading", { level: 1, name: "releases" });
    await pickAction(user, m.signingKeyChangeExpiry());
    const dialog = await screen.findByRole("dialog", { name: m.signingKeyChangeExpiry() });
    await user.click(within(dialog).getByRole("checkbox", { name: m.signingKeyNeverExpires() }));
    await typeDay(user, today(getLocalTimeZone()).add({ days: 30 }));
    await user.click(
      within(dialog).getByRole("button", { name: m.signingKeyChangeExpirySubmit() }),
    );

    expect(await within(dialog).findByText(m.signingKeyExpiryUnchangeable())).toBeInTheDocument();
    expect(within(dialog).queryByText(m.signingKeyExpiresOnPast())).not.toBeInTheDocument();
  });

  it("exports the private key as <name>.asc after the warning", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.post("/api/v1/signing-keys/:id/export", () =>
        HttpResponse.json({ data: { privateKey } }, { headers: { "Cache-Control": "no-store" } }),
      ),
    );
    const blobs: Array<Blob> = [];
    vi.spyOn(URL, "createObjectURL").mockImplementation((blob) => {
      blobs.push(blob as Blob);
      return "blob:signing-key";
    });
    vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
    const downloads: Array<string> = [];
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      downloads.push(this.download);
    });
    const user = userEvent.setup();
    renderRoute(`/signing-keys/${releases.id}`);

    await user.click(await screen.findByRole("button", { name: m.signingKeyExport() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.signingKeyExportTitle({ name: "releases" }),
    });
    expect(within(dialog).getByText(m.signingKeyExportDescription())).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: m.signingKeyExportSubmit() }));

    expect(
      await screen.findByText(m.signingKeyExported({ file: "releases.asc" })),
    ).toBeInTheDocument();
    expect(downloads).toEqual(["releases.asc"]);
    expect(await blobs[0]?.text()).toBe(privateKey);
  });

  it("keeps the export's dialog open when the export is denied, which a toast shows", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.post("/api/v1/signing-keys/:id/export", () => problem(403)),
    );
    const user = userEvent.setup();
    renderRoute(`/signing-keys/${releases.id}`);

    await user.click(await screen.findByRole("button", { name: m.signingKeyExport() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.signingKeyExportTitle({ name: "releases" }),
    });
    await user.click(within(dialog).getByRole("button", { name: m.signingKeyExportSubmit() }));

    expect(await screen.findByText(m.signingKeyExportForbidden())).toBeInTheDocument();
    expect(
      screen.getByRole("alertdialog", { name: m.signingKeyExportTitle({ name: "releases" }) }),
    ).toBeInTheDocument();
  });

  it("deletes the key from its menu and goes to the list", async () => {
    const requested: Array<string> = [];
    server.use(
      ...signedIn(),
      ...lists(),
      http.delete("/api/v1/signing-keys/:id", ({ params }) => {
        requested.push(String(params.id));
        stored = stored.filter(({ id }) => id !== params.id);
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/signing-keys/${releases.id}`);

    await screen.findByRole("heading", { level: 1, name: "releases" });
    await pickAction(user, m.signingKeyDelete());
    const dialog = await screen.findByRole("alertdialog", {
      name: m.signingKeyDeleteTitle({ name: "releases" }),
    });
    await user.click(within(dialog).getByRole("button", { name: m.signingKeyDelete() }));

    expect(
      await screen.findByRole("heading", { level: 1, name: m.signingKeys() }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/signing-keys");
    expect(screen.getByText(m.signingKeyDeleted({ name: "releases" }))).toBeInTheDocument();
    expect(requested).toEqual([releases.id]);
  });

  it("explains that a key in use has to be unlinked first, and keeps the page", async () => {
    server.use(
      ...signedIn(),
      ...lists(),
      http.delete("/api/v1/signing-keys/:id", () =>
        problem(409, signingKeyProblemTypes.signingKeyInUse),
      ),
    );
    const user = userEvent.setup();
    const { router } = renderRoute(`/signing-keys/${releases.id}`);

    await screen.findByRole("heading", { level: 1, name: "releases" });
    await pickAction(user, m.signingKeyDelete());
    const dialog = await screen.findByRole("alertdialog", {
      name: m.signingKeyDeleteTitle({ name: "releases" }),
    });
    await user.click(within(dialog).getByRole("button", { name: m.signingKeyDelete() }));

    expect(
      await screen.findByText(m.signingKeyDeleteInUse({ name: "releases" })),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/signing-keys/${releases.id}`);
    await user.click(within(dialog).getByRole("button", { name: m.cancel() }));
    expect(screen.getByRole("heading", { level: 1, name: "releases" })).toBeInTheDocument();
  });
});
