import { beforeEach, describe, expect, it } from "vitest";

import {
  deletePackage,
  getDownloadPackageUrl,
  getPackage,
  getPackageDependencies,
  getUploadPackageUrl,
  listPackages,
  publishPackage,
  unpublishPackage,
  updatePublications,
  uploadPackage,
} from "@/api/gen/client/packages/packages.ts";
import {
  deleteRepository,
  deleteRepositoryDistribution,
  patchRepositoryDistribution,
} from "@/api/gen/client/repositories/repositories.ts";
import { createHandlers } from "@/mocks/handlers.ts";
import { adminId, readerId, selfId } from "@/mocks/identities-data.ts";
import { fixedPackages } from "@/mocks/packages-data.ts";
import { createPackagesHandlers, maxMockPackageSize } from "@/mocks/packages-handlers.ts";
import { createPackagesStore } from "@/mocks/packages-store.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";
import { createRepositoriesStore } from "@/mocks/repositories-store.ts";
import { errorOf } from "@/test/api-error.ts";
import { server } from "@/test/server.ts";

import type { PackageRecord } from "@/mocks/packages-data.ts";
import type { Actor } from "@/mocks/personas.ts";

const admin: Actor = { id: adminId, persona: "admin" };
const reader: Actor = { id: readerId, persona: "reader" };
const self: Actor = { id: selfId, persona: "self" };

const unknownId = "00000000-0000-4000-8000-0000000000ff";

const [internal, internalEl9, , thirdParty] = fixedRepositories;

// The fixed package of internal with this version and architecture.
function fixedPackage(version: string, architecture = "amd64"): PackageRecord {
  const pkg = fixedPackages.find(
    (candidate) =>
      candidate.repositoryId === internal.id &&
      candidate.version === version &&
      candidate.architecture === architecture,
  );
  if (pkg === undefined) {
    throw new Error(`no fixed package of internal has the version ${version}`);
  }
  return pkg;
}

const hello = fixedPackage("2.10-3");
const helloRc = fixedPackage("2.12~rc1-1");

// The package as the API answers it, without the repository it belongs to.
function responseOf(pkg: PackageRecord): Partial<PackageRecord> {
  const response: Partial<PackageRecord> = { ...pkg };
  delete response.repositoryId;
  return response;
}

// Serves the fixed repositories and packages to actor.
function serveAs(actor: Actor) {
  server.use(
    ...createPackagesHandlers(
      createRepositoriesStore({ actorId: () => actor.id }),
      () => actor,
      createPackagesStore({ actorId: () => actor.id }),
    ),
  );
}

// A body of size bytes, each of them fill.
function fileOf(size: number, fill = 1) {
  return new Blob([new Uint8Array(size).fill(fill)]);
}

const everyPackageAction = [
  "package:delete",
  "package:readDependencies",
  "package:download",
  "package:publish",
  "package:unpublish",
];

// The handlers over stores of the fixed repositories and packages, through the generated client,
// as the UI calls them.
describe("createPackagesHandlers", () => {
  beforeEach(() => {
    serveAs(admin);
  });

  it("answers a package's dependencies to whoever may read them, none for one that states none", async () => {
    serveAs(reader);

    const stated = await getPackageDependencies(internal.id, hello.id);
    expect(stated.data.data.dependencies?.map(({ kind }) => kind)).toEqual([
      "preDepends",
      "depends",
      "suggests",
      "breaks",
      "replaces",
      "provides",
    ]);
    const none = await getPackageDependencies(internal.id, helloRc.id);
    expect(none.data.data).toEqual({ dependencies: [] });
    const { status } = await errorOf(getPackageDependencies(internal.id, unknownId));
    expect(status).toBe(404);
  });

  it("lists a repository's packages in the API's order, with the actions that the admin may do", async () => {
    const response = await listPackages(internal.id);

    expect(response.status).toBe(200);
    expect(
      response.data.data.map(({ name, version, architecture }) => [name, version, architecture]),
    ).toEqual([
      ["hello", "2.12~rc1-1", "amd64"],
      ["hello", "2.10-3", "amd64"],
      ["hello", "2.10-3", "arm64"],
      ["hello", "2.9-1", "amd64"],
      ["pkgsilo-agent", "1:1.4.0", "all"],
    ]);
    expect(response.data.data[1]).toEqual({
      ...responseOf(hello),
      allowedActions: everyPackageAction,
    });
    expect(response.data.data[0].allowedActions).toEqual([
      "package:delete",
      "package:readDependencies",
      "package:download",
      "package:publish",
    ]);
    expect(response.data.pagination).toEqual({ offset: 0, limit: 50, nextOffset: null });
    expect((await listPackages(thirdParty.id)).data.data).toEqual([]);
  });

  it("filters and pages the list", async () => {
    const byDistribution = await listPackages(internal.id, { distribution: "trixie" });
    expect(byDistribution.data.data.map(({ id }) => id)).toContain(hello.id);
    expect(byDistribution.data.data.map(({ id }) => id)).not.toContain(helloRc.id);

    const filtered = await listPackages(internal.id, {
      name: "hello",
      architecture: "amd64",
      limit: 2,
    });
    expect(filtered.data.data.map(({ version }) => version)).toEqual(["2.12~rc1-1", "2.10-3"]);
    expect(filtered.data.pagination.nextOffset).toBe(2);
    expect(await errorOf(listPackages(internal.id, { limit: 0 }))).toMatchObject({ status: 400 });
  });

  it("answers a missing repository or package with 404", async () => {
    for (const request of [
      () => listPackages(unknownId),
      () => uploadPackage(unknownId, fileOf(1)),
      () => getPackage(unknownId, hello.id),
      () => deletePackage(unknownId, hello.id),
    ]) {
      expect(await errorOf(request())).toMatchObject({
        status: 404,
        info: { type: "https://pkgsilo/problems/repository-not-found" },
      });
    }
    for (const request of [
      () => getPackage(internal.id, unknownId),
      () => getPackage(internalEl9.id, hello.id),
      () => deletePackage(internal.id, unknownId),
      () => publishPackage(internal.id, unknownId, "trixie"),
      () => unpublishPackage(internal.id, unknownId, "trixie"),
    ]) {
      expect(await errorOf(request())).toMatchObject({
        status: 404,
        info: { type: "https://pkgsilo/problems/package-not-found" },
      });
    }
  });

  it("gets and deletes a package", async () => {
    expect((await getPackage(internal.id, hello.id)).data.data).toEqual({
      ...responseOf(hello),
      allowedActions: everyPackageAction,
    });
    expect((await deletePackage(internal.id, hello.id)).status).toBe(204);
    expect((await errorOf(getPackage(internal.id, hello.id))).status).toBe(404);
  });

  it("uploads a new package with its Location, published into the distributions named", async () => {
    const created = await uploadPackage(internal.id, fileOf(42), {
      distribution: ["trixie", "bookworm"],
    });

    expect(created.status).toBe(201);
    const { id } = created.data.data;
    expect(created.headers.get("Location")).toBe(
      `/api/v1/repositories/${internal.id}/packages/${id}`,
    );
    expect((await getPackage(internal.id, id)).data.data).toMatchObject({
      name: "upload",
      version: "1.0-42",
      architecture: "amd64",
      filename: "upload_1.0-42_amd64.deb",
      size: 42,
      sha256: expect.stringMatching(/^[0-9a-f]{64}$/) as unknown,
      distributions: ["bookworm", "trixie"],
      createdBy: adminId,
      allowedActions: everyPackageAction,
    });
    const rpm = await uploadPackage(internalEl9.id, fileOf(7));
    expect(rpm.data.data).toMatchObject({
      filename: "upload-1.0-7.x86_64.rpm",
      distributions: [],
      allowedActions: [
        "package:delete",
        "package:readDependencies",
        "package:download",
        "package:publish",
      ],
    });
  });

  it("answers the same file again with 200, and another one of the same size with 409", async () => {
    const created = await uploadPackage(internal.id, fileOf(42), { distribution: ["bookworm"] });
    const again = await uploadPackage(internal.id, fileOf(42), { distribution: ["trixie"] });

    expect(again.status).toBe(200);
    expect(again.data.data).toMatchObject({
      id: created.data.data.id,
      distributions: ["bookworm", "trixie"],
    });
    expect(await errorOf(uploadPackage(internal.id, fileOf(42, 2)))).toMatchObject({
      status: 409,
      info: { type: "https://pkgsilo/problems/package-exists" },
    });
  });

  it("answers an empty, a too large, a wrongly typed upload and a missing distribution", async () => {
    expect(await errorOf(uploadPackage(internal.id, fileOf(0)))).toMatchObject({
      status: 422,
      info: { type: "https://pkgsilo/problems/invalid-package" },
    });
    expect(await errorOf(uploadPackage(internal.id, fileOf(maxMockPackageSize + 1)))).toMatchObject(
      {
        status: 413,
        info: { type: "https://pkgsilo/problems/package-too-large" },
      },
    );
    expect(
      await errorOf(uploadPackage(internal.id, fileOf(1), { distribution: ["trixie", "sid"] })),
    ).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/distribution-not-found" },
    });
    expect((await listPackages(internal.id, { name: "upload" })).data.data).toEqual([]);

    const typed = await fetch(getUploadPackageUrl(internal.id), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    });
    expect(typed.status).toBe(415);
  });

  it("publishes idempotently and unpublishes", async () => {
    expect((await publishPackage(internal.id, helloRc.id, "trixie")).status).toBe(204);
    expect((await publishPackage(internal.id, helloRc.id, "trixie")).status).toBe(204);
    expect((await getPackage(internal.id, helloRc.id)).data.data.distributions).toEqual(["trixie"]);
    expect(await errorOf(publishPackage(internal.id, helloRc.id, "sid"))).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/distribution-not-found" },
    });

    expect((await unpublishPackage(internal.id, helloRc.id, "trixie")).status).toBe(204);
    expect(await errorOf(unpublishPackage(internal.id, helloRc.id, "trixie"))).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/package-not-published" },
    });
    expect(await errorOf(unpublishPackage(internal.id, helloRc.id, "sid"))).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/distribution-not-found" },
    });
  });

  it("publishes several packages in one step, or none", async () => {
    const both = [helloRc.id, hello.id];
    expect(
      (await updatePublications(internal.id, { distribution: "trixie", publish: both })).status,
    ).toBe(204);
    for (const id of both) {
      expect((await getPackage(internal.id, id)).data.data.distributions).toContain("trixie");
    }

    const bookworm = async () =>
      (await listPackages(internal.id, { distribution: "bookworm" })).data.data.map(({ id }) => id);
    const before = await bookworm();
    expect(
      await errorOf(
        updatePublications(internal.id, {
          distribution: "bookworm",
          publish: [helloRc.id, unknownId],
        }),
      ),
    ).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/package-not-found" },
    });
    expect(await bookworm()).toEqual(before);
  });

  it("rejects a change of several packages as the API does", async () => {
    const change = async (body: Parameters<typeof updatePublications>[1]) =>
      errorOf(updatePublications(internal.id, body));

    expect(await change({ distribution: "trixie" })).toMatchObject({ status: 422 });
    expect(
      await change({ distribution: "trixie", publish: [hello.id], unpublish: [hello.id] }),
    ).toMatchObject({ status: 422 });
    expect(await change({ distribution: "sid", publish: [hello.id] })).toMatchObject({
      status: 404,
      info: { type: "https://pkgsilo/problems/distribution-not-found" },
    });
    serveAs(reader);
    expect(await change({ distribution: "trixie", publish: [hello.id] })).toMatchObject({
      status: 403,
    });
  });

  it("answers a publish with a body with 400", async () => {
    const response = await fetch(
      `/api/v1/repositories/${internal.id}/packages/${hello.id}/distributions/trixie`,
      {
        method: "PUT",
        body: "{}",
      },
    );

    expect(response.status).toBe(400);
  });

  it("downloads the file as an attachment of the package's size", async () => {
    const response = await fetch(getDownloadPackageUrl(internal.id, hello.id));

    expect(response.status).toBe(200);
    expect(response.headers.get("Content-Type")).toBe("application/vnd.debian.binary-package");
    expect(response.headers.get("Content-Disposition")).toBe(
      `attachment; filename="${hello.filename}"`,
    );
    expect((await response.arrayBuffer()).byteLength).toBe(hello.size);
  });

  it.each([
    ["reader", reader],
    ["self", self],
  ])("lets the %s only read and download", async (_, actor) => {
    serveAs(actor);

    expect((await getPackage(internal.id, hello.id)).data.data.allowedActions).toEqual([
      "package:readDependencies",
      "package:download",
    ]);
    expect((await fetch(getDownloadPackageUrl(internal.id, hello.id))).status).toBe(200);
    for (const request of [
      () => uploadPackage(internal.id, fileOf(1)),
      () => deletePackage(internal.id, hello.id),
      () => publishPackage(internal.id, helloRc.id, "trixie"),
      () => unpublishPackage(internal.id, hello.id, "trixie"),
    ]) {
      expect(await errorOf(request())).toMatchObject({ status: 403 });
    }
    // A missing distribution is reported before the decision.
    expect((await errorOf(publishPackage(internal.id, helloRc.id, "sid"))).status).toBe(404);
  });
});

// The whole mock API: deleting a repository or a distribution reaches the packages.
describe("createHandlers with packages", () => {
  beforeEach(() => {
    server.use(...createHandlers());
  });

  it("drops a deleted distribution's publications, and a deleted repository's packages", async () => {
    await deleteRepositoryDistribution(internal.id, "trixie");

    expect((await getPackage(internal.id, hello.id)).data.data.distributions).toEqual(["bookworm"]);
    expect((await listPackages(internal.id, { distribution: "trixie" })).data.data).toEqual([]);

    await deleteRepository(internal.id);
    expect((await errorOf(getPackage(internal.id, hello.id))).status).toBe(404);
  });

  it("applies the limit of versions of a distribution, as it's set at the time", async () => {
    const params = { distribution: ["bookworm"] };
    const versions = async () =>
      (await listPackages(internal.id, { name: "upload" })).data.data.map(({ version }) => version);
    for (const size of [10, 11]) {
      await uploadPackage(internal.id, fileOf(size), params);
    }
    await patchRepositoryDistribution(internal.id, "bookworm", { maxVersions: 1 });
    expect(await versions()).toEqual(["1.0-11", "1.0-10"]);

    await uploadPackage(internal.id, fileOf(12), params);
    expect(await versions()).toEqual(["1.0-12"]);
    expect(await errorOf(uploadPackage(internal.id, fileOf(9), params))).toMatchObject({
      status: 409,
      info: {
        type: "https://pkgsilo/problems/version-too-old",
        name: "upload",
        version: "1.0-9",
        distribution: "bookworm",
        maxVersions: 1,
      },
    });
    expect(await versions()).toEqual(["1.0-12"]);
  });
});
