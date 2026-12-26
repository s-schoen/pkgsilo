import { describe, expect, it } from "vitest";

import { adminId } from "@/mocks/identities-data.ts";
import { badRequest } from "@/mocks/problems.ts";
import { fixedDistributions, fixedRepositories } from "@/mocks/repositories-data.ts";
import { createRepositoriesStore } from "@/mocks/repositories-store.ts";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { StoreResult } from "@/mocks/problems.ts";
import type { DistributionRecord } from "@/mocks/repositories-data.ts";

const actorId = "00000000-0000-4000-8000-0000000000aa";
const newId = "00000000-0000-4000-8000-0000000000bb";
const unknownId = "00000000-0000-4000-8000-0000000000ff";
const at = new Date("2026-12-03T12:00:00Z");
const page = { offset: 0, limit: 10 };
const keyId = "00000000-0000-4000-8000-0000000000cc";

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

// bookworm and trixie, the distributions of internal, in the order they were created.
const bookworm: DistributionRecord = {
  repositoryId: internal.id,
  name: "bookworm",
  maxVersions: 0,
  createdBy: adminId,
  updatedBy: adminId,
  createdAt: "2026-01-02T00:00:00Z",
  updatedAt: "2026-01-02T00:00:00Z",
};
const trixie: DistributionRecord = {
  ...bookworm,
  name: "trixie",
  createdAt: "2026-01-03T00:00:00Z",
  updatedAt: "2026-01-03T00:00:00Z",
};

// The distribution of a record, as the API answers it.
function responseOf(record: DistributionRecord) {
  const { name, maxVersions, createdBy, updatedBy, createdAt, updatedAt } = record;
  return { name, maxVersions, createdBy, updatedBy, createdAt, updatedAt };
}

function storeOf(
  repositories: Array<RepositoryResponse> = [internal, el9],
  distributions: Array<DistributionRecord> = [bookworm, trixie],
) {
  return createRepositoriesStore({
    repositories,
    distributions,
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
  it("starts with the fixed repositories and their distributions", () => {
    const store = createRepositoriesStore({ actorId: () => actorId });

    expect(store.list({ offset: 0, limit: 100 }).data).toEqual(fixedRepositories);
    const listed = fixedRepositories.flatMap(
      ({ id }) => valueOf(store.listDistributions(id, { offset: 0, limit: 100 })).data,
    );
    expect(listed).toEqual(fixedDistributions.map(responseOf));
  });

  it("starts without distributions for repositories of the caller's", () => {
    const store = createRepositoriesStore({ repositories: [internal], actorId: () => actorId });

    expect(valueOf(store.listDistributions(internal.id, page)).data).toEqual([]);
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
      signingKeyId: null,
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

  it("links, keeps and unlinks a signing key", () => {
    const store = storeOf();

    const created = valueOf(store.create({ name: "signed", format: "deb", signingKeyId: keyId }));
    expect(created.signingKeyId).toBe(keyId);
    expect(store.linksSigningKey(keyId)).toBe(true);
    expect(
      valueOf(storeOf().create({ name: "plain", format: "deb", signingKeyId: null })),
    ).toMatchObject({ signingKeyId: null });

    expect(valueOf(store.patch(created.id, { description: "Kept" })).signingKeyId).toBe(keyId);
    expect(valueOf(store.patch(created.id, { signingKeyId: null })).signingKeyId).toBeNull();
    expect(store.linksSigningKey(keyId)).toBe(false);

    expect(valueOf(store.replace(created.id, { signingKeyId: keyId })).signingKeyId).toBe(keyId);
    expect(valueOf(store.replace(created.id, { description: "Unlinked" }))).toMatchObject({
      description: "Unlinked",
      signingKeyId: null,
    });
  });

  it("answers a signing key's id that isn't a UUID with 400", () => {
    const store = storeOf();

    expect(problemOf(store.create({ name: "x", format: "deb", signingKeyId: "key" }))).toEqual(
      badRequest,
    );
    expect(problemOf(store.patch(internal.id, { signingKeyId: 1 }))).toEqual(badRequest);
  });

  it("drops the link of a removed repository", () => {
    const store = storeOf([{ ...internal, signingKeyId: keyId }], []);

    expect(store.linksSigningKey(keyId)).toBe(true);
    valueOf(store.remove(internal.id));
    expect(store.linksSigningKey(keyId)).toBe(false);
  });

  it("removes a repository", () => {
    const store = storeOf();

    expect(valueOf(store.remove(internal.id))).toBeUndefined();
    expect(problemOf(store.get(internal.id))).toMatchObject({ status: 404 });
    expect(problemOf(store.remove(internal.id))).toMatchObject({ status: 404 });
    expect(store.list(page).data).toEqual([el9]);
  });

  it("lists a page of a repository's distributions in the order of creation", () => {
    const store = storeOf();

    expect(valueOf(store.listDistributions(internal.id, { offset: 1, limit: 1 }))).toEqual({
      data: [responseOf(trixie)],
      pagination: { offset: 1, limit: 1, nextOffset: null },
    });
    expect(valueOf(store.listDistributions(el9.id, page)).data).toEqual([]);
    expect(problemOf(store.listDistributions(unknownId, page))).toMatchObject({ status: 404 });
  });

  it("creates a distribution as the actor, at now", () => {
    const store = storeOf();

    const created = valueOf(store.createDistribution(el9.id, { name: "el9.4" }));

    expect(created).toEqual({
      name: "el9.4",
      maxVersions: 0,
      createdBy: actorId,
      updatedBy: actorId,
      createdAt: at.toISOString(),
      updatedAt: at.toISOString(),
    });
    expect(valueOf(store.listDistributions(el9.id, page)).data).toEqual([created]);
  });

  it("creates a distribution with a limit, and changes it as the actor, at now", () => {
    const store = storeOf();

    expect(
      valueOf(store.createDistribution(internal.id, { name: "sid", maxVersions: 3 })).maxVersions,
    ).toBe(3);
    const patched = valueOf(store.patchDistribution(internal.id, "bookworm", { maxVersions: 5 }));

    expect(patched).toEqual({
      ...responseOf(bookworm),
      maxVersions: 5,
      updatedBy: actorId,
      updatedAt: at.toISOString(),
    });
    expect(valueOf(store.getDistribution(internal.id, "bookworm"))).toEqual(patched);
    expect(valueOf(store.getDistribution(internal.id, "trixie"))).toEqual(responseOf(trixie));
  });

  it("changes nothing with an empty patch of a distribution", () => {
    expect(valueOf(storeOf().patchDistribution(internal.id, "bookworm", {}))).toEqual(
      responseOf(bookworm),
    );
  });

  it.each([
    { maxVersions: -1, detail: "must be no less than 0" },
    { maxVersions: null, detail: "cannot be null" },
    { maxVersions: 2147483648, detail: "must be no greater than 2147483647" },
  ])("rejects the limit $maxVersions in both writes", ({ maxVersions, detail }) => {
    const store = storeOf();
    const problem = { type: invalidBody, errors: [{ pointer: "#/maxVersions", detail }] };

    expect(
      problemOf(store.createDistribution(internal.id, { name: "sid", maxVersions })),
    ).toMatchObject(problem);
    expect(
      problemOf(store.patchDistribution(internal.id, "bookworm", { maxVersions })),
    ).toMatchObject(problem);
  });

  it("answers a patch that it can't decode with 400, and a missing distribution with its 404", () => {
    const store = storeOf();

    for (const body of [{ maxVersions: 1.5 }, { maxVersions: "3" }, { name: "sid" }]) {
      expect(problemOf(store.patchDistribution(internal.id, "bookworm", body))).toMatchObject({
        status: 400,
      });
    }
    expect(problemOf(store.patchDistribution(el9.id, "bookworm", {}))).toMatchObject({
      type: "https://pkgsilo/problems/distribution-not-found",
    });
    expect(problemOf(store.patchDistribution(unknownId, "bookworm", {}))).toMatchObject({
      type: "https://pkgsilo/problems/repository-not-found",
    });
  });

  it("checks a distribution's body, and its repository", () => {
    const store = storeOf();

    expect(problemOf(store.createDistribution(internal.id, { name: "Sid" }))).toMatchObject({
      type: invalidBody,
      errors: [
        {
          pointer: "#/name",
          detail:
            "must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'",
        },
      ],
    });
    expect(problemOf(store.createDistribution(internal.id, {}))).toMatchObject({
      type: invalidBody,
      errors: [{ pointer: "#/name", detail: "cannot be blank" }],
    });
    expect(problemOf(store.createDistribution(internal.id, { name: 1 }))).toMatchObject({
      status: 400,
    });
    expect(store.checkDistribution({ name: "sid", other: true }, "create")).toMatchObject({
      status: 400,
    });
    expect(problemOf(store.createDistribution(unknownId, { name: "sid" }))).toMatchObject({
      status: 404,
      type: "https://pkgsilo/problems/repository-not-found",
    });
  });

  it("answers a taken name with distribution-name-taken, only within its repository", () => {
    const store = storeOf();

    expect(problemOf(store.createDistribution(internal.id, { name: "bookworm" }))).toMatchObject({
      status: 409,
      type: "https://pkgsilo/problems/distribution-name-taken",
    });
    expect(valueOf(store.createDistribution(el9.id, { name: "bookworm" })).name).toBe("bookworm");
  });

  it("gets a distribution, and answers a missing one with distribution-not-found", () => {
    const store = storeOf();

    expect(valueOf(store.getDistribution(internal.id, "trixie"))).toEqual(responseOf(trixie));
    expect(problemOf(store.getDistribution(el9.id, "trixie"))).toMatchObject({
      status: 404,
      type: "https://pkgsilo/problems/distribution-not-found",
    });
    expect(problemOf(store.getDistribution(unknownId, "trixie"))).toMatchObject({
      type: "https://pkgsilo/problems/repository-not-found",
    });
  });

  it("removes a distribution, and answers a missing one with distribution-not-found", () => {
    const store = storeOf();

    expect(valueOf(store.removeDistribution(internal.id, "bookworm"))).toBeUndefined();
    expect(valueOf(store.listDistributions(internal.id, page)).data).toEqual([responseOf(trixie)]);
    expect(problemOf(store.removeDistribution(internal.id, "bookworm"))).toMatchObject({
      status: 404,
      type: "https://pkgsilo/problems/distribution-not-found",
    });
    expect(problemOf(store.removeDistribution(unknownId, "trixie"))).toMatchObject({
      type: "https://pkgsilo/problems/repository-not-found",
    });
  });

  it("names a repository's distributions in the order they were created", () => {
    const store = storeOf();

    expect(store.distributionNames(internal.id)).toEqual(["bookworm", "trixie"]);
    expect(store.distributionNames(el9.id)).toEqual([]);
    expect(store.distributionNames(unknownId)).toEqual([]);
    store.patchDistribution(internal.id, "bookworm", { maxVersions: 5 });
    expect(store.maxVersions(internal.id, "bookworm")).toBe(5);
    expect(store.maxVersions(internal.id, "sid")).toBe(0);
  });

  it("removes a repository's distributions with it", () => {
    // A new repository gets the id of the removed one.
    const store = createRepositoriesStore({
      repositories: [internal],
      distributions: [bookworm],
      actorId: () => actorId,
      newId: () => internal.id,
    });

    valueOf(store.remove(internal.id));
    valueOf(store.create({ name: "internal", format: "deb" }));

    expect(valueOf(store.listDistributions(internal.id, page)).data).toEqual([]);
  });
});
