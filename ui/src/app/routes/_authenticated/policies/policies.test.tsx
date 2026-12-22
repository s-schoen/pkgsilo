import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";

import { getListIdentitiesMockHandler } from "@/api/gen/client/identities/identities.msw.ts";
import { PolicyResponseAllowedActionsItem } from "@/api/gen/client/model/policyResponseAllowedActionsItem.ts";
import { getListPoliciesMockHandler } from "@/api/gen/client/policies/policies.msw.ts";
import { toastQueue } from "@/components/ui/toast";
import { PKGSILO_ID } from "@/features/identities/utils/identity-name.ts";
import { allActions } from "@/mocks/actions.ts";
import { m } from "@/paraglide/messages.js";
import { dashboard } from "@/test/dashboard.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";

const hour = 60 * 60 * 1000;

// Every action on a policy: the actor may do everything to the policies it can read.
const allowedActions = Object.values(PolicyResponseAllowedActionsItem);

// readers, which the signed-in identity created; administrators, which pkgsilo created; and a
// policy whose name the actor can't read, by a creator it can't read either.
const policies: Array<PolicyResponse> = [
  {
    id: "00000000-0000-4000-8000-000000000201",
    name: "readers",
    createdBy: testIdentity.id,
    createdAt: new Date(Date.now() - 24 * hour).toISOString(),
    updatedAt: new Date(Date.now() - 3 * hour).toISOString(),
    allowedActions,
  },
  {
    id: "00000000-0000-4000-8000-000000000202",
    name: "administrators",
    createdBy: PKGSILO_ID,
    createdAt: new Date(Date.now() - 48 * hour).toISOString(),
    updatedAt: new Date(Date.now() - 24 * hour).toISOString(),
    allowedActions,
  },
  {
    id: "00000000-0000-4000-8000-000000000203",
    createdBy: "00000000-0000-4000-8000-000000000099",
    allowedActions,
  },
];
const [readers, administrators, hidden] = policies as [
  PolicyResponse,
  PolicyResponse,
  PolicyResponse,
];

// The policies that the API has: policies at the start of each test, without the ones that
// deletePolicies deleted, so that a refetch lists what's left.
let stored: Array<PolicyResponse> = [];

// The API's lists: the policies, and the identities that resolve their creators.
function lists() {
  return [
    getListPoliciesMockHandler(() => ({
      data: stored,
      pagination: { offset: 0, limit: 100, nextOffset: null },
    })),
    getListIdentitiesMockHandler({
      data: [testIdentity],
      pagination: { offset: 0, limit: 100, nextOffset: null },
    }),
  ];
}

// Answers a delete with 204, or with 403 for the ids in denied, and records the ids it was asked
// for.
function deletePolicies(requested: Array<string>, denied: Array<string> = []) {
  return http.delete("/api/v1/policies/:id", ({ params }) => {
    const id = String(params.id);
    requested.push(id);
    if (denied.includes(id)) {
      return HttpResponse.json(
        { type: "about:blank", title: "Forbidden", status: 403 },
        { status: 403, headers: { "Content-Type": "application/problem+json" } },
      );
    }
    stored = stored.filter((policy) => policy.id !== id);
    return new HttpResponse(null, { status: 204 });
  });
}

async function findRows() {
  const list = await screen.findByRole("grid", { name: m.policies() });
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

// Selects the rows of these policies, then presses Delete and confirms the dialog.
async function deleteSelected(user: ReturnType<typeof userEvent.setup>, ids: Array<string>) {
  await findRows();
  for (const id of ids) {
    await user.click(within(rowOf(id)).getByRole("checkbox"));
  }
  await user.click(screen.getByRole("button", { name: m.dataTableDelete() }));
  const dialog = await screen.findByRole("alertdialog", {
    name: m.dataTableDeleteTitle({ count: ids.length }),
  });
  await user.click(within(dialog).getByRole("button", { name: m.dataTableDelete() }));
}

describe("/policies", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = policies;
  });

  it("lists the policies by name, with the id for a name it can't read", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/policies");

    expect(
      await screen.findByRole("heading", { level: 1, name: m.policies() }),
    ).toBeInTheDocument();
    // Ordered by the shown name: the id's digits before the letters.
    expect(await rowIds()).toEqual([hidden.id, administrators.id, readers.id]);
    expect(screen.getByText(hidden.id)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: m.policyNew() })).toBeInTheDocument();
  });

  it("shows the creator and the last change as chips", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/policies");

    const [hiddenRow, administratorsRow, readersRow] = (await findRows()) as [
      HTMLElement,
      HTMLElement,
      HTMLElement,
    ];
    expect(within(readersRow).getByText(testIdentity.displayName)).toBeInTheDocument();
    expect(within(readersRow).getByText("3 hours ago")).toBeInTheDocument();
    expect(within(administratorsRow).getByText("pkgsilo")).toBeInTheDocument();
    expect(within(administratorsRow).getByText("yesterday")).toBeInTheDocument();
    expect(within(hiddenRow).getByText(m.identityUnknown())).toBeInTheDocument();
  });

  it("links a row to its policy's page", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/policies");

    await findRows();
    expect(
      within(rowOf(administrators.id)).getByRole("link", { name: "administrators" }),
    ).toHaveAttribute("href", `/policies/${administrators.id}`);
  });

  it("marks the menu's Policies as the current page", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute("/policies");

    const section = await screen.findByRole("list", { name: m.administration() });
    expect(within(section).getByRole("link", { name: m.policies() })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("filters by creator and orders by the URL", async () => {
    server.use(...signedIn(), ...lists());
    renderRoute(`/policies?createdBy=${testIdentity.id},${PKGSILO_ID}&sort=-name`);

    await waitFor(async () => {
      expect(await rowIds()).toEqual([readers.id, administrators.id]);
    });
  });

  it("says when there are no policies", async () => {
    stored = [];
    server.use(...signedIn(), ...lists());
    renderRoute("/policies");

    expect(await screen.findByText(m.policiesEmpty())).toBeInTheDocument();
    // The header's button and the empty state's.
    expect(screen.getAllByRole("button", { name: m.policyNew() })).toHaveLength(2);
  });

  it("deletes a policy, says so in a toast, and reloads the permissions", async () => {
    const requested: Array<string> = [];
    let permissionLoads = 0;
    server.use(...signedIn(), ...lists(), deletePolicies(requested));
    // Counts the loads of the permissions list, which the delete invalidates.
    server.use(
      http.get("*/api/v1/identities/:identityID/permissions", () => {
        permissionLoads += 1;
        return HttpResponse.json({ data: { id: testIdentity.id, allowedActions: allActions } });
      }),
    );
    const user = userEvent.setup();
    renderRoute("/policies");

    await findRows();
    const before = permissionLoads;
    await deleteSelected(user, [administrators.id]);

    expect(
      await screen.findByText(m.policyDeleted({ name: "administrators" })),
    ).toBeInTheDocument();
    expect(requested).toEqual([administrators.id]);
    expect(await rowIds()).toEqual([hidden.id, readers.id]);
    await waitFor(() => {
      expect(permissionLoads).toBeGreaterThan(before);
    });
  });

  it("deletes several policies", async () => {
    server.use(...signedIn(), ...lists(), deletePolicies([]));
    const user = userEvent.setup();
    renderRoute("/policies");

    await deleteSelected(user, [readers.id, hidden.id]);

    expect(await screen.findByText(m.policiesDeleted({ count: 2 }))).toBeInTheDocument();
    expect(await rowIds()).toEqual([administrators.id]);
  });

  it("reports a partly failed delete and keeps the policies it couldn't delete", async () => {
    const requested: Array<string> = [];
    server.use(...signedIn(), ...lists(), deletePolicies(requested, [hidden.id]));
    const user = userEvent.setup();
    renderRoute("/policies");

    await deleteSelected(user, [readers.id, hidden.id]);

    expect(
      await screen.findByText(m.policiesDeletedPartly({ deleted: 1, count: 2 })),
    ).toBeInTheDocument();
    expect(requested.toSorted()).toEqual([readers.id, hidden.id].toSorted());
    await waitFor(async () => {
      expect(await rowIds()).toEqual([hidden.id, administrators.id]);
    });
  });
});

// The list of an actor that may only read, as the mock's reader: no policy allows it anything, and
// the permissions list has only the reads.
describe("/policies as a reader", () => {
  beforeEach(() => {
    toastQueue.clear();
    stored = policies.map((policy) => ({ ...policy, allowedActions: [] }));
  });

  function signedInAsReader() {
    server.use(...signedIn(), ...lists());
    // After signedIn(), whose permissions it replaces.
    server.use(permissions(["policy:read", "identity:read"]));
  }

  it("doesn't offer to create a policy", async () => {
    signedInAsReader();
    renderRoute("/policies");

    await findRows();
    expect(screen.queryByRole("button", { name: m.policyNew() })).not.toBeInTheDocument();
  });

  it("doesn't offer to create the first policy either", async () => {
    stored = [];
    signedInAsReader();
    renderRoute("/policies");

    expect(await screen.findByText(m.policiesEmpty())).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.policyNew() })).not.toBeInTheDocument();
  });

  it("doesn't offer to delete", async () => {
    signedInAsReader();
    const user = userEvent.setup();
    renderRoute("/policies");

    await findRows();
    await user.click(within(rowOf(administrators.id)).getByRole("checkbox"));
    expect(screen.getByText(m.dataTableSelected({ count: 1 }))).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: m.dataTableDelete() })).not.toBeInTheDocument();
  });

  it("hides the Policies entry without policy:read", async () => {
    server.use(...signedIn(), ...dashboard());
    server.use(permissions(["identity:read"]));
    renderRoute("/");

    const section = await screen.findByRole("list", { name: m.administration() });
    expect(within(section).queryByRole("link", { name: m.policies() })).not.toBeInTheDocument();
  });
});
