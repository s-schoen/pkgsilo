import { beforeEach, describe, expect, it } from "vitest";

import { getDistributionIndex } from "@/api/gen/client/indexes/indexes.ts";
import {
  createRepository,
  createRepositoryDistribution,
  deleteRepository,
  deleteRepositoryDistribution,
  getRepository,
  getRepositoryDistribution,
  listRepositories,
  listRepositoryDistributions,
  patchRepository,
  patchRepositoryDistribution,
  replaceRepository,
} from "@/api/gen/client/repositories/repositories.ts";
import { adminId, readerId, selfId } from "@/mocks/identities-data.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";
import { createRepositoriesHandlers } from "@/mocks/repositories-handlers.ts";
import { createRepositoriesStore } from "@/mocks/repositories-store.ts";
import { fixedSigningKeys } from "@/mocks/signing-keys-data.ts";
import { createSigningKeysStore } from "@/mocks/signing-keys-store.ts";
import { errorOf } from "@/test/api-error.ts";
import { server } from "@/test/server.ts";

import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { Actor } from "@/mocks/personas.ts";

const admin: Actor = { id: adminId, persona: "admin" };
const reader: Actor = { id: readerId, persona: "reader" };
const self: Actor = { id: selfId, persona: "self" };

const unknownId = "00000000-0000-4000-8000-0000000000ff";

// The fixed repository with this name.
function fixedRepository(name: string): RepositoryResponse {
  const repository = fixedRepositories.find((candidate) => candidate.name === name);
  if (repository === undefined) {
    throw new Error(`no fixed repository has the name ${name}`);
  }
  return repository;
}

const internal = fixedRepository("internal");
const thirdParty = fixedRepository("third-party");
// releases never expires, so linking it never fails on the clock; nightly-2025 expired.
const [releases, , expired] = fixedSigningKeys;

// Serves the fixed repositories to actor.
function serveAs(actor: Actor) {
  server.use(
    ...createRepositoriesHandlers(
      createRepositoriesStore({ actorId: () => actor.id }),
      () => actor,
    ),
  );
}

const everyRepositoryAction = [
  "repository:delete",
  "repository:update:description",
  "repository:update:signingKeyId",
  "repository:readDistributions",
  "repository:createDistribution",
  "repository:updateDistribution",
  "repository:deleteDistribution",
  "repository:pull",
];

// The handlers over a store of the fixed repositories, through the generated client, as the UI
// calls them.
describe("createRepositoriesHandlers", () => {
  beforeEach(() => {
    serveAs(admin);
  });

  it("lists a page in the collection envelope, with the actions that the admin may do", async () => {
    const response = await listRepositories({ offset: 0, limit: 3 });

    expect(response.status).toBe(200);
    expect(response.data.data).toEqual(
      fixedRepositories
        .slice(0, 3)
        .map((repository) => ({ ...repository, allowedActions: everyRepositoryAction })),
    );
    expect(response.data.pagination).toEqual({ offset: 0, limit: 3, nextOffset: 3 });
  });

  it("finds a repository by its exact name", async () => {
    expect((await listRepositories({ name: "internal" })).data.data.map(({ id }) => id)).toEqual([
      internal.id,
    ]);
    expect((await listRepositories({ name: "intern" })).data.data).toEqual([]);
  });

  it("creates a repository with its Location, which later requests find", async () => {
    const created = await createRepository({
      name: "qa",
      format: "rpm",
      description: "Line one\nLine two",
    });

    expect(created.status).toBe(201);
    const { id } = created.data.data;
    expect(created.headers.get("Location")).toBe(`/api/v1/repositories/${id}`);
    expect((await getRepository(id)).data.data).toMatchObject({
      name: "qa",
      format: "rpm",
      description: "Line one\nLine two",
      createdBy: adminId,
      allowedActions: everyRepositoryAction,
    });
  });

  it("answers a taken name with 409, an invalid name with invalid-body", async () => {
    expect(await errorOf(createRepository({ name: "internal", format: "rpm" }))).toMatchObject({
      status: 409,
      info: { type: "https://pkgsilo/problems/repository-name-taken" },
    });
    expect(await errorOf(createRepository({ name: "Internal", format: "deb" }))).toMatchObject({
      status: 422,
      info: { type: "https://pkgsilo/problems/invalid-body", errors: [{ pointer: "#/name" }] },
    });
  });

  it("patches and replaces the description", async () => {
    const patched = await patchRepository(internal.id, { description: "Patched\n" });
    expect(patched.data.data).toMatchObject({
      name: internal.name,
      description: "Patched\n",
      updatedBy: adminId,
    });

    const replaced = await replaceRepository(internal.id, {});
    expect(replaced.data.data.description).toBe("");
    expect((await getRepository(internal.id)).data.data.description).toBe("");
  });

  it("links a signing key, and keeps or unlinks the current one with the field action alone", async () => {
    const created = await createRepository({
      name: "qa",
      format: "deb",
      signingKeyId: releases.id,
    });
    expect(created.data.data.signingKeyId).toBe(releases.id);

    const linked = await patchRepository(thirdParty.id, { signingKeyId: releases.id });
    expect(linked.data.data.signingKeyId).toBe(releases.id);
    expect((await getRepository(thirdParty.id)).data.data.signingKeyId).toBe(releases.id);

    const unlinked = await replaceRepository(thirdParty.id, { description: "Unsigned" });
    expect(unlinked.data.data.signingKeyId).toBeNull();
  });

  it("answers a missing signing key with 404 and an expired one with 422", async () => {
    for (const request of [
      createRepository({ name: "qa", format: "deb", signingKeyId: unknownId }),
      patchRepository(internal.id, { signingKeyId: unknownId }),
    ]) {
      expect(await errorOf(request)).toMatchObject({
        status: 404,
        info: { type: "https://pkgsilo/problems/signing-key-not-found" },
      });
    }
    expect(
      await errorOf(replaceRepository(internal.id, { signingKeyId: expired.id })),
    ).toMatchObject({
      status: 422,
      info: { type: "https://pkgsilo/problems/signing-key-expired" },
    });
  });

  it("keeps a current signing key that expired since", async () => {
    const keys = createSigningKeysStore({ actorId: () => adminId });
    const repositories = createRepositoriesStore({
      actorId: () => adminId,
      repositories: [{ ...internal, signingKeyId: expired.id }],
    });
    server.use(...createRepositoriesHandlers(repositories, () => admin, {}, keys));

    const kept = await replaceRepository(internal.id, { signingKeyId: expired.id });

    expect(kept.data.data.signingKeyId).toBe(expired.id);
  });

  it("answers a missing repository with 404", async () => {
    for (const request of [
      getRepository(unknownId),
      getRepository("not-a-uuid"),
      patchRepository(unknownId, { description: "x" }),
      replaceRepository(unknownId, {}),
      deleteRepository(unknownId),
    ]) {
      expect(await errorOf(request)).toMatchObject({
        status: 404,
        info: { type: "https://pkgsilo/problems/repository-not-found" },
      });
    }
  });

  it("deletes a repository", async () => {
    expect((await deleteRepository(internal.id)).status).toBe(204);

    expect((await errorOf(getRepository(internal.id))).status).toBe(404);
    expect((await listRepositories()).data.data.map(({ id }) => id)).not.toContain(internal.id);
    expect((await errorOf(listRepositoryDistributions(internal.id))).status).toBe(404);
  });

  it("lists a repository's distributions in the order of creation", async () => {
    const response = await listRepositoryDistributions(internal.id, { offset: 0, limit: 1 });

    expect(response.data.data.map(({ name }) => name)).toEqual(["bookworm"]);
    expect(response.data.pagination).toEqual({ offset: 0, limit: 1, nextOffset: 1 });
  });

  it("creates a distribution with its Location, which a get finds, and deletes it", async () => {
    const created = await createRepositoryDistribution(internal.id, { name: "sid" });

    expect(created.status).toBe(201);
    expect(created.headers.get("Location")).toBe(
      `/api/v1/repositories/${internal.id}/distributions/sid`,
    );
    expect(created.data.data).toMatchObject({ name: "sid", createdBy: adminId });
    expect((await getRepositoryDistribution(internal.id, "sid")).data.data).toEqual(
      created.data.data,
    );
    expect((await deleteRepositoryDistribution(internal.id, "sid")).status).toBe(204);
    expect(
      (await listRepositoryDistributions(internal.id)).data.data.map(({ name }) => name),
    ).toEqual(["bookworm", "trixie"]);
  });

  it("changes a distribution's limit of versions", async () => {
    const patched = await patchRepositoryDistribution(internal.id, "bookworm", { maxVersions: 5 });

    expect(patched.data.data).toMatchObject({ name: "bookworm", maxVersions: 5 });
    expect((await getRepositoryDistribution(internal.id, "bookworm")).data.data).toEqual(
      patched.data.data,
    );
    expect(
      await errorOf(patchRepositoryDistribution(internal.id, "bookworm", { maxVersions: -1 })),
    ).toMatchObject({ status: 422, info: { errors: [{ pointer: "#/maxVersions" }] } });
  });

  it("answers the distributions' problems", async () => {
    expect(
      await errorOf(createRepositoryDistribution(internal.id, { name: "bookworm" })),
    ).toMatchObject({
      status: 409,
      info: { type: "https://pkgsilo/problems/distribution-name-taken" },
    });
    expect(await errorOf(createRepositoryDistribution(internal.id, { name: "Sid" }))).toMatchObject(
      { status: 422, info: { errors: [{ pointer: "#/name" }] } },
    );
    for (const request of [
      getRepositoryDistribution(internal.id, "sid"),
      patchRepositoryDistribution(internal.id, "sid", { maxVersions: 5 }),
      deleteRepositoryDistribution(internal.id, "sid"),
    ]) {
      expect(await errorOf(request)).toMatchObject({
        status: 404,
        info: { type: "https://pkgsilo/problems/distribution-not-found" },
      });
    }
    for (const request of [
      listRepositoryDistributions(unknownId),
      createRepositoryDistribution(unknownId, { name: "sid" }),
      getRepositoryDistribution(unknownId, "sid"),
      patchRepositoryDistribution(unknownId, "sid", { maxVersions: 5 }),
      deleteRepositoryDistribution(unknownId, "sid"),
    ]) {
      expect(await errorOf(request)).toMatchObject({
        status: 404,
        info: { type: "https://pkgsilo/problems/repository-not-found" },
      });
    }
  });
});

describe("createRepositoriesHandlers' index", () => {
  beforeEach(() => {
    serveAs(admin);
  });

  it("answers a signed deb distribution's index with the Release files and Packages", async () => {
    const index = (await getDistributionIndex(internal.id, "bookworm")).data.data;

    expect(index).toMatchObject({
      version: 1,
      signingKeyId: releases.id,
      fingerprint: releases.fingerprint,
    });
    expect(index.files?.map(({ path }) => path)).toEqual([
      "InRelease",
      "Release",
      "Release.gpg",
      "main/binary-all/Packages.gz",
      "main/binary-all/Packages.xz",
      "main/binary-amd64/Packages.gz",
      "main/binary-amd64/Packages.xz",
    ]);
    expect(index.files?.every(({ sha256 }) => /^[0-9a-f]{64}$/.test(sha256))).toBe(true);
  });

  it("answers an unsigned rpm distribution's index with repomd.xml and no signature", async () => {
    const internalEl9 = fixedRepository("internal-el9");
    const index = (await getDistributionIndex(internalEl9.id, "el9")).data.data;

    expect(index).toMatchObject({ signingKeyId: null, fingerprint: null });
    const paths = index.files?.map(({ path }) => path) ?? [];
    expect(paths).toContain("repodata/repomd.xml");
    expect(paths.filter((path) => path.endsWith(".xml.gz"))).toHaveLength(3);
    expect(paths.some((path) => path.endsWith(".asc"))).toBe(false);
  });

  it("answers a missing repository or distribution with their 404s", async () => {
    expect(await errorOf(getDistributionIndex(unknownId, "bookworm"))).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/repository-not-found" },
    });
    expect(await errorOf(getDistributionIndex(internal.id, "sid"))).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/distribution-not-found" },
    });
  });
});

describe("createRepositoriesHandlers for the reader and self", () => {
  it.each([
    { actor: reader, actions: ["repository:readDistributions", "repository:pull"] },
    { actor: self, actions: ["repository:readDistributions"] },
  ])(
    "allows only reading, and pulling to the reader, to $actor.persona",
    async ({ actor, actions }) => {
      serveAs(actor);

      const response = await listRepositories({ offset: 0, limit: 100 });

      expect(response.data.data.map(({ description }) => description)).toEqual(
        fixedRepositories.map(({ description }) => description),
      );
      expect(response.data.data.map(({ allowedActions }) => allowedActions)).toEqual(
        fixedRepositories.map(() => actions),
      );
      expect(
        (await listRepositoryDistributions(internal.id)).data.data.map(({ name }) => name),
      ).toEqual(["bookworm", "trixie"]);
      expect((await getRepositoryDistribution(internal.id, "bookworm")).data.data.name).toBe(
        "bookworm",
      );
    },
  );

  it("denies every write", async () => {
    serveAs(reader);

    expect(
      await errorOf(createRepository({ name: "qa", format: "deb", description: "QA" })),
    ).toMatchObject({
      status: 403,
      info: {
        type: "https://pkgsilo/problems/fields-denied",
        errors: [{ pointer: "#/name" }, { pointer: "#/format" }, { pointer: "#/description" }],
      },
    });
    expect(await errorOf(patchRepository(internal.id, { signingKeyId: null }))).toMatchObject({
      status: 403,
      info: {
        type: "https://pkgsilo/problems/fields-denied",
        errors: [{ pointer: "#/signingKeyId" }],
      },
    });
    expect(await errorOf(patchRepository(internal.id, { description: "x" }))).toMatchObject({
      status: 403,
      info: {
        type: "https://pkgsilo/problems/fields-denied",
        errors: [{ pointer: "#/description" }],
      },
    });
    expect(await errorOf(replaceRepository(internal.id, {}))).toMatchObject({
      status: 403,
      info: { type: "https://pkgsilo/problems/fields-denied" },
    });
    expect((await patchRepository(internal.id, {})).data.data.name).toBe(internal.name);
    expect(await errorOf(deleteRepository(internal.id))).toMatchObject({
      status: 403,
      info: { type: "about:blank" },
    });
    expect((await getRepository(internal.id)).data.data).toMatchObject({
      name: internal.name,
      description: internal.description,
    });
    for (const request of [
      createRepositoryDistribution(internal.id, { name: "sid" }),
      patchRepositoryDistribution(internal.id, "bookworm", { maxVersions: 5 }),
      deleteRepositoryDistribution(internal.id, "bookworm"),
    ]) {
      expect(await errorOf(request)).toMatchObject({ status: 403, info: { type: "about:blank" } });
    }
  });
});
