import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { m } from "@/paraglide/messages.js";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { CreateKeyRequest } from "@/api/gen/client/model/createKeyRequest.ts";
import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { KeyResponse } from "@/api/gen/client/model/keyResponse.ts";
import type { Action } from "@/features/permissions/types/action.ts";

const day = 24 * 60 * 60 * 1000;

function daysFromNow(days: number) {
  return new Date(Date.now() + days * day).toISOString();
}

// grace, whose keys the tests show, and ada, the signed-in identity, who created them.
const grace: IdentityResponse = {
  id: "00000000-0000-4000-8000-000000000003",
  username: "grace",
  allowedActions: [],
};
const ada: IdentityResponse = { ...testIdentity, allowedActions: [] };

// grace's keys: one that expires, one that never does and was never used, and one that has
// expired; ci is the newest, legacy the oldest.
const ci: KeyResponse = {
  id: "00000000-0000-4000-8000-0000000000a1",
  identityId: grace.id,
  name: "ci",
  keySuffix: "ab12",
  expiresAt: daysFromNow(30),
  lastUsedAt: daysFromNow(-1),
  createdBy: ada.id,
  createdAt: daysFromNow(-2),
  allowedActions: ["apikey:delete"],
};
const laptop: KeyResponse = {
  id: "00000000-0000-4000-8000-0000000000a2",
  identityId: grace.id,
  name: "laptop",
  keySuffix: "cd34",
  expiresAt: null,
  lastUsedAt: null,
  createdBy: ada.id,
  createdAt: daysFromNow(-10),
  allowedActions: ["apikey:delete"],
};
const legacy: KeyResponse = {
  id: "00000000-0000-4000-8000-0000000000a3",
  identityId: grace.id,
  name: "legacy",
  keySuffix: "ef56",
  expiresAt: daysFromNow(-3),
  lastUsedAt: daysFromNow(-5),
  createdBy: ada.id,
  createdAt: daysFromNow(-100),
  allowedActions: ["apikey:delete"],
};

// The identities, and grace's password, which isn't set: the page loads it with the keys.
function listIdentities() {
  return [
    getListIdentitiesMockHandler({
      data: [ada, grace],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
    http.get("/api/v1/identities/:id/password", () =>
      HttpResponse.json(
        { type: "about:blank", title: "Not Found", status: 404 },
        { status: 404, headers: { "Content-Type": "application/problem+json" } },
      ),
    ),
    // The page loads grace's sessions and groups for their tabs too; these tests don't look at them.
    http.get("/api/v1/identities/:id/sessions", () =>
      HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } }),
    ),
    http.get("/api/v1/groups", () =>
      HttpResponse.json({ data: [], pagination: { offset: 0, limit: 100, nextOffset: null } }),
    ),
  ];
}

// Answers grace's keys, in an order that isn't the tab's, and records the requests.
function listKeys(keys: Array<KeyResponse>, requests: Array<string> = []) {
  return http.get("/api/v1/identities/:id/api-keys", ({ request }) => {
    requests.push(request.url);
    return HttpResponse.json({
      data: keys,
      pagination: { offset: 0, limit: 100, nextOffset: null },
    });
  });
}

// Answers a delete with 204, or with a problem of this status for the keys in failing, and records
// the deleted keys' ids.
function deleteKeys(deleted: Array<string>, failing: Partial<Record<string, number>> = {}) {
  return http.delete("/api/v1/identities/:id/api-keys/:keyId", ({ params }) => {
    const id = String(params.keyId);
    const status = failing[id];
    if (status !== undefined) {
      return HttpResponse.json(
        { type: "about:blank", title: "Failed", status },
        { status, headers: { "Content-Type": "application/problem+json" } },
      );
    }
    deleted.push(id);
    return new HttpResponse(null, { status: 204 });
  });
}

// Creates a key: answers with the full key, and adds it to the keys that the list handler answers,
// newest first; records the requests' bodies.
function createKeys(keys: Array<KeyResponse>, requests: Array<CreateKeyRequest>) {
  return http.post("/api/v1/identities/:id/api-keys", async ({ request }) => {
    const body = (await request.json()) as CreateKeyRequest;
    requests.push(body);
    const created: KeyResponse = {
      id: "00000000-0000-4000-8000-0000000000b1",
      identityId: grace.id,
      name: body.name,
      keySuffix: newKey.slice(-4),
      expiresAt: body.expiresAt ?? null,
      lastUsedAt: null,
      createdBy: ada.id,
      createdAt: new Date().toISOString(),
      allowedActions: ["apikey:delete"],
    };
    keys.unshift(created);
    return HttpResponse.json({ data: { ...created, key: newKey } }, { status: 201 });
  });
}

const newKey = "psk_3f9a0c1e7b2d4a68c5e1f0a9b8d7c6e5";

// Signs in as ada, who may do what actions allow on grace's keys (all by default), with grace's
// keys.
function setUp(keys: Array<KeyResponse>, actions?: ReadonlyArray<Action>) {
  server.use(...signedIn(), ...listIdentities(), listKeys(keys));
  if (actions !== undefined) {
    server.use(permissions(actions));
  }
}

async function findKeys() {
  const grid = await screen.findByRole("grid", { name: m.apiKeys() });
  return within(grid).getAllByRole("row");
}

function rowOf(name: string) {
  return screen.getByRole("row", { name });
}

// Selects the rows of these keys, then presses Delete and confirms the dialog.
async function deleteSelected(user: ReturnType<typeof userEvent.setup>, names: Array<string>) {
  await findKeys();
  for (const name of names) {
    await user.click(within(rowOf(name)).getByRole("checkbox"));
  }
  await user.click(screen.getByRole("button", { name: m.dataTableDelete() }));
  const dialog = await screen.findByRole("alertdialog", {
    name: m.dataTableDeleteTitle({ count: names.length }),
  });
  await user.click(within(dialog).getByRole("button", { name: m.dataTableDelete() }));
}

describe("/identities/$id's API keys", () => {
  beforeEach(() => {
    toastQueue.clear();
  });

  it("lists the identity's keys, newest first, with their properties", async () => {
    setUp([legacy, ci, laptop]);
    renderRoute(`/identities/${grace.id}`);

    expect(await screen.findByRole("tab", { name: m.apiKeys() })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    const rows = await findKeys();
    expect(rows.map((row) => row.getAttribute("aria-label"))).toEqual(["ci", "laptop", "legacy"]);
    // No Display popover in the tab.
    expect(screen.queryByRole("button", { name: m.dataTableDisplay() })).not.toBeInTheDocument();

    const ciRow = within(rowOf("ci"));
    expect(ciRow.getByText(m.apiKeySuffixValue({ suffix: "ab12" }))).toBeInTheDocument();
    expect(ciRow.getByText("in 1 month")).toBeInTheDocument();
    expect(ciRow.getByText("yesterday")).toBeInTheDocument();
    expect(ciRow.getByText(testIdentity.displayName)).toBeInTheDocument();
    expect(ciRow.getByText("2 days ago")).toBeInTheDocument();

    const laptopRow = within(rowOf("laptop"));
    expect(laptopRow.getByText(m.apiKeyExpiresNever())).toBeInTheDocument();
    expect(laptopRow.getByText(m.apiKeyNeverUsed())).toBeInTheDocument();

    expect(within(rowOf("legacy")).getByText(m.apiKeyExpired())).toBeInTheDocument();
  });

  it("shows the empty state, with Create API key where the actor may create one", async () => {
    setUp([]);
    renderRoute(`/identities/${grace.id}`);

    expect(await screen.findByText(m.apiKeysEmpty())).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.apiKeyCreate() })).toBeInTheDocument();
  });

  it("shows a reader the empty state without Create API key", async () => {
    setUp([], ["identity:read", "apikey:read"]);
    renderRoute(`/identities/${grace.id}`);

    expect(await screen.findByText(m.apiKeysEmpty())).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.apiKeyCreate() })).not.toBeInTheDocument();
  });

  it("shows an actor that may only create keys the tab, without loading the list", async () => {
    const requests: Array<string> = [];
    server.use(...signedIn(), ...listIdentities(), listKeys([ci], requests));
    server.use(permissions(["identity:read", "apikey:create:name"]));
    renderRoute(`/identities/${grace.id}`);

    expect(await screen.findByRole("tab", { name: m.apiKeys() })).toBeInTheDocument();
    expect(screen.getByText(m.apiKeysEmpty())).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.apiKeyCreate() })).toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it("hides the tab bar without a visible tab, and doesn't load the keys", async () => {
    const requests: Array<string> = [];
    server.use(...signedIn(), ...listIdentities(), listKeys([ci], requests));
    server.use(permissions(["identity:read"]));
    renderRoute(`/identities/${grace.id}`);

    await screen.findByRole("heading", { level: 1, name: "grace" });
    expect(screen.queryByRole("tablist")).not.toBeInTheDocument();
    expect(screen.queryByText(m.apiKeys())).not.toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it("selects the API keys tab for a tab in the URL that isn't there", async () => {
    setUp([ci]);
    const { router } = renderRoute(`/identities/${grace.id}?tab=nope`);

    expect(await screen.findByRole("tab", { name: m.apiKeys() })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(router.state.location.search).toEqual({});
  });

  it("deletes a key and says so", async () => {
    const deleted: Array<string> = [];
    setUp([ci, laptop]);
    server.use(deleteKeys(deleted));
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await deleteSelected(user, ["laptop"]);

    expect(await screen.findByText(m.apiKeyDeleted({ name: "laptop" }))).toBeInTheDocument();
    expect(deleted).toEqual([laptop.id]);
    await waitFor(() => {
      expect(screen.queryByRole("row", { name: "laptop" })).not.toBeInTheDocument();
    });
    expect(rowOf("ci")).toBeInTheDocument();
  });

  it("deletes several keys and keeps the one whose delete failed", async () => {
    const deleted: Array<string> = [];
    setUp([ci, laptop, legacy]);
    server.use(deleteKeys(deleted, { [legacy.id]: 500 }));
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await deleteSelected(user, ["ci", "laptop", "legacy"]);

    expect(
      await screen.findByText(m.apiKeysDeletedPartly({ deleted: 2, count: 3 })),
    ).toBeInTheDocument();
    expect(deleted.toSorted()).toEqual([ci.id, laptop.id].toSorted());
    await waitFor(async () => {
      const rows = await findKeys();
      expect(rows.map((row) => row.getAttribute("aria-label"))).toEqual(["legacy"]);
    });
  });

  it("drops a key that isn't found without counting it as deleted", async () => {
    setUp([ci, laptop, legacy]);
    server.use(deleteKeys([], { [laptop.id]: 404, [legacy.id]: 500 }));
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await deleteSelected(user, ["ci", "laptop", "legacy"]);

    expect(
      await screen.findByText(m.apiKeysDeletedPartly({ deleted: 1, count: 3 })),
    ).toBeInTheDocument();
    await waitFor(async () => {
      const rows = await findKeys();
      expect(rows.map((row) => row.getAttribute("aria-label"))).toEqual(["legacy"]);
    });
  });

  it.each([
    { name: "a key", keys: [ci] },
    { name: "several keys", keys: [ci, laptop] },
  ])("doesn't say that $name was deleted when the API finds none", async ({ keys }) => {
    setUp(keys);
    server.use(deleteKeys([], { [ci.id]: 404, [laptop.id]: 404 }));
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await deleteSelected(
      user,
      keys.map(({ name }) => name ?? ""),
    );

    const count = keys.length;
    expect(await screen.findByText(m.apiKeysDeleteNotFound({ count }))).toBeInTheDocument();
    expect(screen.queryByText(m.apiKeyDeleted({ name: "ci" }))).not.toBeInTheDocument();
    expect(screen.queryByText(m.apiKeysDeleted({ count }))).not.toBeInTheDocument();
    expect(await screen.findByText(m.apiKeysEmpty())).toBeInTheDocument();
  });

  it("says so when the actor may not delete the key", async () => {
    setUp([ci]);
    server.use(deleteKeys([], { [ci.id]: 403 }));
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await deleteSelected(user, ["ci"]);

    expect(await screen.findByText(m.apiKeysDeleteForbidden({ count: 1 }))).toBeInTheDocument();
  });

  it("doesn't offer to delete a key that doesn't allow it", async () => {
    setUp([{ ...ci, allowedActions: [] }], ["identity:read", "apikey:read"]);
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await findKeys();
    await user.click(within(rowOf("ci")).getByRole("checkbox"));
    expect(screen.queryByRole("button", { name: m.dataTableDelete() })).not.toBeInTheDocument();
  });

  it("creates a key, shows it once, and lists it after Done", async () => {
    const keys = [ci];
    const requests: Array<CreateKeyRequest> = [];
    server.use(...signedIn(), ...listIdentities(), listKeys(keys), createKeys(keys, requests));
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await findKeys();
    await user.click(screen.getByRole("button", { name: m.apiKeyCreate() }));
    const form = await screen.findByRole("dialog", { name: m.apiKeyCreate() });
    await user.type(within(form).getByLabelText(m.apiKeyName()), "deploy");
    await user.click(within(form).getByRole("button", { name: m.apiKeyCreateSubmit() }));

    const reveal = await screen.findByRole("dialog", { name: m.apiKeyCreatedTitle() });
    expect(within(reveal).getByRole("textbox", { name: m.apiKey() })).toHaveValue(newKey);
    expect(within(reveal).getByText(m.apiKeyCopyNow())).toBeInTheDocument();
    expect(requests).toHaveLength(1);
    expect(requests[0]?.name).toBe("deploy");
    // 90 days, the expiry that the dialog starts with.
    expect(Date.parse(requests[0]?.expiresAt ?? "")).toBeGreaterThan(Date.now() + 89 * day);

    await user.click(within(reveal).getByRole("button", { name: m.done() }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    await waitFor(async () => {
      const rows = await findKeys();
      expect(rows.map((row) => row.getAttribute("aria-label"))).toEqual(["deploy", "ci"]);
    });
  });

  it("creates a key that never expires where the actor may not set the expiry", async () => {
    const keys: Array<KeyResponse> = [];
    const requests: Array<CreateKeyRequest> = [];
    server.use(...signedIn(), ...listIdentities(), listKeys(keys), createKeys(keys, requests));
    server.use(permissions(["identity:read", "apikey:read", "apikey:create:name"]));
    const user = userEvent.setup();
    renderRoute(`/identities/${grace.id}`);

    await user.click(await screen.findByRole("button", { name: m.apiKeyCreate() }));
    const form = await screen.findByRole("dialog", { name: m.apiKeyCreate() });
    expect(within(form).queryByText(m.apiKeyExpiration())).not.toBeInTheDocument();
    await user.type(within(form).getByLabelText(m.apiKeyName()), "deploy");
    await user.click(within(form).getByRole("button", { name: m.apiKeyCreateSubmit() }));

    const reveal = await screen.findByRole("dialog", { name: m.apiKeyCreatedTitle() });
    expect(requests).toEqual([{ name: "deploy" }]);
    await user.click(within(reveal).getByRole("button", { name: m.done() }));
    expect(await screen.findByRole("row", { name: "deploy" })).toBeInTheDocument();
  });

  it("doesn't offer to create a key to a reader", async () => {
    setUp([ci], ["identity:read", "apikey:read"]);
    renderRoute(`/identities/${grace.id}`);

    await findKeys();
    expect(screen.queryByRole("button", { name: m.apiKeyCreate() })).not.toBeInTheDocument();
  });
});
