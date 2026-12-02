import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import {
  getDeletePolicyMockHandler,
  getListPoliciesMockHandler,
} from "@/api/gen/client/policies/policies.msw.ts";
import { getListPoliciesQueryKey } from "@/api/gen/client/policies/policies.ts";
import { permissionsQueryKeyPrefix } from "@/features/permissions/api/permissions-query.ts";
import { policiesCollection } from "@/features/policies/api/policies-collection.ts";
import { policyProblemTypes } from "@/features/policies/utils/api-problem.ts";
import { createTestClients } from "@/test/clients.ts";
import { server } from "@/test/server.ts";

import type { PatchPolicyRequest } from "@/api/gen/client/model/patchPolicyRequest.ts";
import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";
import type { InsertPolicyMetadata } from "@/features/policies/api/policies-collection.ts";

const admins: PolicyResponse = {
  id: "id-admins",
  name: "administrators",
  source: "permit (principal, action, resource);",
};
const readers: PolicyResponse = {
  id: "id-readers",
  name: "readers",
  source: 'permit (principal, action == Action::"identity:read", resource);',
};

// The list of the API over policies, in pages of limit.
function listOf(policies: Array<PolicyResponse>) {
  return getListPoliciesMockHandler(({ request }) => {
    const url = new URL(request.url);
    const offset = Number(url.searchParams.get("offset") ?? 0);
    const limit = Number(url.searchParams.get("limit") ?? 100);
    const next = offset + limit;
    return {
      data: policies.slice(offset, next),
      pagination: { offset, limit, nextOffset: next < policies.length ? next : null },
    };
  });
}

function problem(status: number, type = "about:blank") {
  return () =>
    HttpResponse.json(
      { type, title: "Problem", status },
      { status, headers: { "Content-Type": "application/problem+json" } },
    );
}

// Answers a PATCH with the policy and the patch, and records the patch in bodies.
function patchOf(bodies: Array<PatchPolicyRequest>) {
  return http.patch("*/api/v1/policies/:id", async ({ request, params }) => {
    const body = (await request.json()) as PatchPolicyRequest;
    bodies.push(body);
    return HttpResponse.json({
      data: { ...admins, ...body, id: String(params.id), updatedAt: "2026-12-02T12:00:00Z" },
    });
  });
}

async function loadedCollection() {
  const clients = createTestClients();
  const collection = clients.dbClient.collection(policiesCollection);
  await collection.preload();
  return { ...clients, collection };
}

describe("policiesCollection", () => {
  it("loads every page of the list", async () => {
    const many = Array.from({ length: 150 }, (_, index) => ({
      id: `id-${String(index)}`,
      name: `policy${String(index)}`,
    }));
    server.use(listOf(many));

    const { collection } = await loadedCollection();

    expect(collection.size).toBe(150);
    expect(collection.get("id-149")).toMatchObject(many[149] ?? {});
  });

  it("creates a policy with the API's id, hands it to onCreated and reloads the permissions", async () => {
    server.use(
      listOf([admins]),
      http.post("*/api/v1/policies", async ({ request }) => {
        const body = (await request.json()) as { name: string; source: string };
        return HttpResponse.json({ data: { id: "id-new", ...body } }, { status: 201 });
      }),
    );
    const { collection, queryClient } = await loadedCollection();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    const onCreated = vi.fn<InsertPolicyMetadata["onCreated"]>();

    await collection
      .insert(
        { id: "pending", name: readers.name, source: readers.source },
        { metadata: { onCreated } satisfies InsertPolicyMetadata },
      )
      .when("settled");

    const created = { id: "id-new", name: readers.name, source: readers.source };
    expect(collection.get("id-new")).toMatchObject(created);
    expect(collection.has("pending")).toBe(false);
    expect(onCreated).toHaveBeenCalledWith(created);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: permissionsQueryKeyPrefix });
  });

  it("patches only the changed fields and keeps the API's answer", async () => {
    const bodies: Array<PatchPolicyRequest> = [];
    server.use(listOf([admins, readers]), patchOf(bodies));
    const { collection } = await loadedCollection();

    await collection
      .update(admins.id, (draft) => {
        draft.name = "owners";
      })
      .when("settled");

    expect(bodies).toEqual([{ name: "owners" }]);
    expect(collection.get(admins.id)).toMatchObject({
      name: "owners",
      updatedAt: "2026-12-02T12:00:00Z",
    });
  });

  it("reloads the permissions and the policies after a change of a source", async () => {
    const bodies: Array<PatchPolicyRequest> = [];
    server.use(listOf([admins, readers]), patchOf(bodies));
    const { collection, queryClient } = await loadedCollection();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");

    await collection
      .update(admins.id, (draft) => {
        draft.source = "forbid (principal, action, resource);";
      })
      .when("settled");

    expect(bodies).toEqual([{ source: "forbid (principal, action, resource);" }]);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: permissionsQueryKeyPrefix });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: getListPoliciesQueryKey() });
  });

  it("doesn't reload the permissions after a rename", async () => {
    server.use(listOf([admins, readers]), patchOf([]));
    const { collection, queryClient } = await loadedCollection();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");

    await collection
      .update(admins.id, (draft) => {
        draft.name = "owners";
      })
      .when("settled");

    expect(invalidate).not.toHaveBeenCalledWith({ queryKey: permissionsQueryKeyPrefix });
  });

  it("deletes a policy and reloads the permissions", async () => {
    server.use(listOf([admins, readers]), getDeletePolicyMockHandler());
    const { collection, queryClient } = await loadedCollection();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");

    await collection.delete(readers.id).when("settled");

    expect(collection.has(readers.id)).toBe(false);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: permissionsQueryKeyPrefix });
  });

  it("deletes a policy that the API doesn't know anymore", async () => {
    server.use(
      listOf([admins, readers]),
      http.delete("*/api/v1/policies/:id", problem(404, policyProblemTypes.policyNotFound)),
    );
    const { collection } = await loadedCollection();

    await collection.delete(readers.id).when("settled");

    expect(collection.has(readers.id)).toBe(false);
  });

  it("rolls a denied delete back, and rejects with the API's error", async () => {
    server.use(listOf([admins, readers]), http.delete("*/api/v1/policies/:id", problem(403)));
    const { collection } = await loadedCollection();

    await expect(collection.delete(readers.id).when("settled")).rejects.toMatchObject({
      status: 403,
    });
    expect(collection.has(readers.id)).toBe(true);
  });
});
