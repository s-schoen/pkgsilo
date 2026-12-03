import { describe, expect, it } from "vitest";

import { adminId } from "@/mocks/identities-data.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";
import { createRepositoriesStore } from "@/mocks/repositories-store.ts";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { StoreResult } from "@/mocks/problems.ts";

const actorId = "00000000-0000-4000-8000-0000000000aa";
const newId = "00000000-0000-4000-8000-0000000000bb";
const unknownId = "00000000-0000-4000-8000-0000000000ff";
const at = new Date("2026-12-03T12:00:00Z");
const page = { offset: 0, limit: 10 };

const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000001",
  name: "internal",
  format: "deb",
  description: "Team packages\n\n* nightly",
  createdBy: adminId,
  updatedBy: adminId,
  createdAt: "2026-01-01T00:00:00Z",
  updatedAt: "2026-01-01T00:00:00Z",
};
const el9: RepositoryResponse = {
  ...internal,
  id: "00000000-0000-4000-8000-000000000002",
  name: "el9",
  format: "rpm",
  description: "",
};

function storeOf(repositories: Array<RepositoryResponse> = [internal, el9]) {
  return createRepositoriesStore({
    repositories,
    actorId: () => actorId,
    now: () => at,
    newId: () => newId,
  });
}

// The value of a result that must have succeeded.
function valueOf<T>(result: StoreResult<T>): T {
  if (!result.ok) {
    throw new Error(`expected success, got ${result.problem.type}`);
  }
  return result.value;
}

// The problem of a result that must have failed.
function problemOf<T>(result: StoreResult<T>) {
  if (result.ok) {
    throw new Error("expected a problem");
  }
  return result.problem;
}

const invalidBody = "https://pkgsilo/problems/invalid-body";
const controlCharacters = "must not contain control characters other than tabs and line breaks";

describe("createRepositoriesStore", () => {
  it("starts with the fixed repositories", () => {
    const store = createRepositoriesStore({ actorId: () => actorId });

    expect(store.list({ offset: 0, limit: 100 }).data).toEqual(fixedRepositories);
  });

  it("lists a page in the order of creation, with only the visible ones and the name", () => {
    const store = storeOf();

    expect(store.list({ offset: 1, limit: 1 })).toEqual({
      data: [el9],
      pagination: { offset: 1, limit: 1, nextOffset: null },
    });
    expect(store.list(page, ({ id }) => id === el9.id).data).toEqual([el9]);
    expect(store.list(page, undefined, "internal").data).toEqual([internal]);
    expect(store.list(page, ({ id }) => id === el9.id, "internal").data).toEqual([]);
    expect(store.list(page, undefined, "missing").data).toEqual([]);
  });

  it("gets a repository, and answers a missing one with repository-not-found", () => {
    const store = storeOf();

    expect(valueOf(store.get(internal.id))).toEqual(internal);
    expect(problemOf(store.get(unknownId))).toMatchObject({
      status: 404,
      type: "https://pkgsilo/problems/repository-not-found",
    });
  });

  it("creates a repository as the actor, at now, with an empty description by default", () => {
    const store = storeOf();

    const created = valueOf(store.create({ name: "public", format: "rpm" }));

    expect(created).toEqual({
      id: newId,
      name: "public",
      format: "rpm",
      description: "",
      createdBy: actorId,
      updatedBy: actorId,
      createdAt: at.toISOString(),
      updatedAt: at.toISOString(),
    });
    expect(store.list(page).data.map(({ id }) => id)).toEqual([internal.id, el9.id, newId]);
  });

  it("checks the body's fields", () => {
    const store = storeOf();

    expect(problemOf(store.create({}))).toMatchObject({
      status: 422,
      type: invalidBody,
      errors: [
        { pointer: "#/name", detail: "cannot be blank" },
        { pointer: "#/format", detail: "cannot be blank" },
      ],
    });
    expect(
      problemOf(store.create({ name: "Public", format: "apk", description: "a\u0000b" })),
    ).toMatchObject({
      type: invalidBody,
      errors: [
        { pointer: "#/name", detail: expect.stringMatching(/^must consist of/) as string },
        { pointer: "#/format", detail: "must be one of deb and rpm" },
        { pointer: "#/description", detail: controlCharacters },
      ],
    });
    expect(problemOf(store.create({ name: "a".repeat(65), format: "deb" }))).toMatchObject({
      errors: [{ pointer: "#/name", detail: "the length must be between 1 and 64" }],
    });
    expect(problemOf(store.patch(internal.id, { description: null }))).toMatchObject({
      type: invalidBody,
      errors: [{ pointer: "#/description", detail: "cannot be null" }],
    });
    expect(problemOf(store.create({ name: 1, format: "deb" }))).toMatchObject({ status: 400 });
    expect(store.check({}, "patch")).toBeUndefined();
    expect(store.check({ description: null }, "create")).toEqual(
      problemOf(store.create({ description: null })),
    );
  });

  it("rejects the name and the format in a replace or a patch, since they're fixed", () => {
    const store = storeOf();

    expect(problemOf(store.patch(internal.id, { name: "renamed" }))).toMatchObject({ status: 400 });
    expect(problemOf(store.replace(internal.id, { format: "rpm" }))).toMatchObject({
      status: 400,
    });
    expect(valueOf(store.get(internal.id))).toEqual(internal);
  });

  it("answers a taken name with repository-name-taken, across formats", () => {
    const store = storeOf();

    expect(problemOf(store.create({ name: "el9", format: "deb" }))).toMatchObject({
      status: 409,
      type: "https://pkgsilo/problems/repository-name-taken",
    });
  });

  it("patches the description, and nothing without it", () => {
    const store = storeOf();

    expect(valueOf(store.patch(internal.id, {}))).toEqual(internal);
    const edited = valueOf(store.patch(internal.id, { description: "Line\r\n\tindented" }));
    expect(edited).toEqual({
      ...internal,
      description: "Line\r\n\tindented",
      updatedBy: actorId,
      updatedAt: at.toISOString(),
    });
    expect(valueOf(store.get(internal.id))).toEqual(edited);
  });

  it("replaces the description, and empties it without one", () => {
    const store = storeOf();

    expect(valueOf(store.replace(internal.id, { description: "New" })).description).toBe("New");
    expect(valueOf(store.replace(internal.id, {})).description).toBe("");
    expect(problemOf(store.replace(unknownId, {}))).toMatchObject({ status: 404 });
  });

  it("removes a repository", () => {
    const store = storeOf();

    expect(valueOf(store.remove(internal.id))).toBeUndefined();
    expect(problemOf(store.get(internal.id))).toMatchObject({ status: 404 });
    expect(problemOf(store.remove(internal.id))).toMatchObject({ status: 404 });
    expect(store.list(page).data).toEqual([el9]);
  });
});
