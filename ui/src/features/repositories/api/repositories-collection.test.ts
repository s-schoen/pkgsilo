import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import {
  getDeleteRepositoryMockHandler,
  getListRepositoriesMockHandler,
} from "@/api/gen/client/repositories/repositories.msw.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { repositoryProblemTypes } from "@/features/repositories/utils/api-problem.ts";
import { createTestClients } from "@/test/clients.ts";
import { server } from "@/test/server.ts";

import type { CreateRepositoryRequest } from "@/api/gen/client/model/createRepositoryRequest.ts";
import type { PatchRepositoryRequest } from "@/api/gen/client/model/patchRepositoryRequest.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { InsertRepositoryMetadata } from "@/features/repositories/api/repositories-collection.ts";

const internal: RepositoryResponse = {
  id: "id-internal",
  name: "internal",
  format: "deb",
  description: "Team packages",
};
const el9: RepositoryResponse = { id: "id-el9", name: "el9", format: "rpm", description: "" };

// The list of the API over repositories, in pages of limit.
function listOf(repositories: Array<RepositoryResponse>) {
  return getListRepositoriesMockHandler(({ request }) => {
    const url = new URL(request.url);
    const offset = Number(url.searchParams.get("offset") ?? 0);
    const limit = Number(url.searchParams.get("limit") ?? 100);
    const next = offset + limit;
    return {
      data: repositories.slice(offset, next),
      pagination: { offset, limit, nextOffset: next < repositories.length ? next : null },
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

// Answers a POST with the new repository, and records the request in bodies.
function createOf(bodies: Array<CreateRepositoryRequest>) {
  return http.post("*/api/v1/repositories", async ({ request }) => {
    const body = (await request.json()) as CreateRepositoryRequest;
    bodies.push(body);
    return HttpResponse.json({ data: { id: "id-new", description: "", ...body } }, { status: 201 });
  });
}

// The collection, loaded.
async function loadedCollection() {
  const clients = createTestClients();
  const collection = clients.dbClient.collection(repositoriesCollection);
  await collection.preload();
  return { ...clients, collection };
}

describe("repositoriesCollection", () => {
  it("loads every page of the list", async () => {
    const many = Array.from({ length: 150 }, (_, index) => ({
      id: `id-${String(index)}`,
      name: `repo${String(index)}`,
    }));
    server.use(listOf(many));

    const { collection } = await loadedCollection();

    expect(collection.size).toBe(150);
    expect(collection.get("id-149")).toMatchObject(many[149] ?? {});
  });

  it("creates a repository with the API's id and hands it to onCreated", async () => {
    const bodies: Array<CreateRepositoryRequest> = [];
    server.use(listOf([internal]), createOf(bodies));
    const { collection } = await loadedCollection();
    const onCreated = vi.fn<InsertRepositoryMetadata["onCreated"]>();

    await collection
      .insert(
        { id: "pending", name: "public", format: "rpm", description: "Line one\nLine two" },
        { metadata: { onCreated } satisfies InsertRepositoryMetadata },
      )
      .when("settled");

    const created = {
      id: "id-new",
      name: "public",
      format: "rpm",
      description: "Line one\nLine two",
    };
    expect(bodies).toEqual([{ name: "public", format: "rpm", description: "Line one\nLine two" }]);
    expect(collection.get("id-new")).toMatchObject(created);
    expect(collection.has("pending")).toBe(false);
    expect(onCreated).toHaveBeenCalledWith(created);
  });

  it("leaves an empty description out of the create", async () => {
    const bodies: Array<CreateRepositoryRequest> = [];
    server.use(listOf([]), createOf(bodies));
    const { collection } = await loadedCollection();

    await collection
      .insert({ id: "pending", name: "public", format: "deb", description: "" })
      .when("settled");

    expect(bodies).toEqual([{ name: "public", format: "deb" }]);
  });

  it("patches the description and keeps the API's answer", async () => {
    const bodies: Array<PatchRepositoryRequest> = [];
    server.use(
      listOf([internal, el9]),
      http.patch("*/api/v1/repositories/:id", async ({ request, params }) => {
        const body = (await request.json()) as PatchRepositoryRequest;
        bodies.push(body);
        return HttpResponse.json({
          data: { ...internal, ...body, id: String(params.id), updatedAt: "2026-12-03T12:00:00Z" },
        });
      }),
    );
    const { collection } = await loadedCollection();

    await collection
      .update(internal.id, (draft) => {
        draft.description = "Line one\r\n\tLine two";
      })
      .when("settled");

    expect(bodies).toEqual([{ description: "Line one\r\n\tLine two" }]);
    expect(collection.get(internal.id)).toMatchObject({
      description: "Line one\r\n\tLine two",
      updatedAt: "2026-12-03T12:00:00Z",
    });
  });

  it("deletes a repository", async () => {
    server.use(listOf([internal, el9]), getDeleteRepositoryMockHandler());
    const { collection } = await loadedCollection();

    await collection.delete(el9.id).when("settled");

    expect(collection.has(el9.id)).toBe(false);
  });

  it("deletes a repository that the API doesn't know anymore", async () => {
    server.use(
      listOf([internal, el9]),
      http.delete(
        "*/api/v1/repositories/:id",
        problem(404, repositoryProblemTypes.repositoryNotFound),
      ),
    );
    const { collection } = await loadedCollection();

    await collection.delete(el9.id).when("settled");

    expect(collection.has(el9.id)).toBe(false);
  });

  it("rolls a denied delete back, and rejects with the API's error", async () => {
    server.use(listOf([internal, el9]), http.delete("*/api/v1/repositories/:id", problem(403)));
    const { collection } = await loadedCollection();

    await expect(collection.delete(el9.id).when("settled")).rejects.toMatchObject({
      status: 403,
    });
    expect(collection.has(el9.id)).toBe(true);
  });
});
