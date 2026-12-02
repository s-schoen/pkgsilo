import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import {
  getDeleteGroupMockHandler,
  getListGroupsMockHandler,
} from "@/api/gen/client/groups/groups.msw.ts";
import { getListGroupsQueryKey } from "@/api/gen/client/groups/groups.ts";
import {
  groupsCollection,
  identityGroupsQueryKey,
} from "@/features/groups/api/groups-collection.ts";
import { groupProblemTypes } from "@/features/groups/utils/api-problem.ts";
import { permissionsQueryKeyPrefix } from "@/features/permissions/api/permissions-query.ts";
import { createTestClients } from "@/test/clients.ts";
import { server } from "@/test/server.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { PatchGroupRequest } from "@/api/gen/client/model/patchGroupRequest.ts";
import type { InsertGroupMetadata } from "@/features/groups/api/groups-collection.ts";
import type { QueryClient } from "@tanstack/react-query";

const admins: GroupResponse = { id: "id-admins", name: "admins" };
const builders: GroupResponse = { id: "id-builders", name: "builders" };

// The list of the API over groups, in pages of limit.
function listOf(groups: Array<GroupResponse>) {
  return getListGroupsMockHandler(({ request }) => {
    const url = new URL(request.url);
    const offset = Number(url.searchParams.get("offset") ?? 0);
    const limit = Number(url.searchParams.get("limit") ?? 100);
    const next = offset + limit;
    return {
      data: groups.slice(offset, next),
      pagination: { offset, limit, nextOffset: next < groups.length ? next : null },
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

async function loadedCollection() {
  const clients = createTestClients();
  const collection = clients.dbClient.collection(groupsCollection);
  await collection.preload();
  return { ...clients, collection };
}

// Two identities' lists of their groups, as if their pages had loaded them, whose ids it returns.
function loadIdentityGroups(queryClient: QueryClient) {
  const ids = ["id-grace", "id-alan"];
  queryClient.setQueryData(identityGroupsQueryKey("id-grace"), [admins, builders]);
  queryClient.setQueryData(identityGroupsQueryKey("id-alan"), []);
  return ids;
}

function isInvalidated(queryClient: QueryClient, queryKey: ReadonlyArray<unknown>) {
  return queryClient.getQueryState(queryKey)?.isInvalidated;
}

describe("groupsCollection", () => {
  it("loads every page of the list", async () => {
    const many = Array.from({ length: 150 }, (_, index) => ({
      id: `id-${String(index)}`,
      name: `group${String(index)}`,
    }));
    server.use(listOf(many));

    const { collection } = await loadedCollection();

    expect(collection.size).toBe(150);
    expect(collection.get("id-149")).toMatchObject(many[149] ?? {});
  });

  it("creates a group with the API's id and hands it to onCreated", async () => {
    server.use(
      listOf([admins]),
      http.post("*/api/v1/groups", async ({ request }) => {
        const body = (await request.json()) as { name: string };
        return HttpResponse.json({ data: { id: "id-new", ...body } }, { status: 201 });
      }),
    );
    const { collection } = await loadedCollection();
    const onCreated = vi.fn<InsertGroupMetadata["onCreated"]>();

    await collection
      .insert(
        { id: "pending", name: "readers" },
        { metadata: { onCreated } satisfies InsertGroupMetadata },
      )
      .when("settled");

    expect(collection.get("id-new")).toMatchObject({ id: "id-new", name: "readers" });
    expect(collection.has("pending")).toBe(false);
    expect(onCreated).toHaveBeenCalledWith({ id: "id-new", name: "readers" });
  });

  it("patches only the changed fields and keeps the API's answer", async () => {
    let body: PatchGroupRequest | undefined;
    server.use(
      listOf([admins, builders]),
      http.patch("*/api/v1/groups/:id", async ({ request, params }) => {
        body = (await request.json()) as PatchGroupRequest;
        return HttpResponse.json({
          data: { ...admins, ...body, id: String(params.id), updatedAt: "2026-11-30T12:00:00Z" },
        });
      }),
    );
    const { collection } = await loadedCollection();

    await collection
      .update(admins.id, (draft) => {
        draft.name = "owners";
      })
      .when("settled");

    expect(body).toEqual({ name: "owners" });
    expect(collection.get(admins.id)).toMatchObject({
      name: "owners",
      updatedAt: "2026-11-30T12:00:00Z",
    });
  });

  it("refreshes every identity's groups after a rename, but not its own list", async () => {
    server.use(
      listOf([admins, builders]),
      http.patch("*/api/v1/groups/:id", async ({ request, params }) => {
        const body = (await request.json()) as PatchGroupRequest;
        return HttpResponse.json({ data: { ...admins, ...body, id: String(params.id) } });
      }),
    );
    const { collection, queryClient } = await loadedCollection();
    const identityIds = loadIdentityGroups(queryClient);

    await collection
      .update(admins.id, (draft) => {
        draft.name = "owners";
      })
      .when("settled");

    for (const identityId of identityIds) {
      expect(isInvalidated(queryClient, identityGroupsQueryKey(identityId))).toBe(true);
    }
    // The rename wrote the list's row already.
    expect(isInvalidated(queryClient, getListGroupsQueryKey())).toBe(false);
  });

  it("deletes a group and invalidates the permissions and every identity's groups", async () => {
    server.use(listOf([admins, builders]), getDeleteGroupMockHandler());
    const { collection, queryClient } = await loadedCollection();
    const identityIds = loadIdentityGroups(queryClient);
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");

    await collection.delete(builders.id).when("settled");

    expect(collection.has(builders.id)).toBe(false);
    expect(collection.size).toBe(1);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: permissionsQueryKeyPrefix });
    for (const identityId of identityIds) {
      expect(isInvalidated(queryClient, identityGroupsQueryKey(identityId))).toBe(true);
    }
  });

  it("deletes a group that the API doesn't know anymore", async () => {
    server.use(
      listOf([admins, builders]),
      http.delete("*/api/v1/groups/:id", problem(404, groupProblemTypes.groupNotFound)),
    );
    const { collection } = await loadedCollection();

    await collection.delete(builders.id).when("settled");

    expect(collection.has(builders.id)).toBe(false);
  });

  it("rolls a denied delete back, and rejects with the API's error", async () => {
    server.use(listOf([admins, builders]), http.delete("*/api/v1/groups/:id", problem(403)));
    const { collection } = await loadedCollection();

    await expect(collection.delete(builders.id).when("settled")).rejects.toMatchObject({
      status: 403,
    });
    expect(collection.has(builders.id)).toBe(true);
  });
});
