import { describe, expect, it } from "vitest";

import { fixedPackages } from "@/mocks/packages-data.ts";
import { createPackagesStore, derivePackage } from "@/mocks/packages-store.ts";

import type { PackageRecord } from "@/mocks/packages-data.ts";
import type { Upload } from "@/mocks/packages-store.ts";

const actorId = "00000000-0000-4000-8000-0000000000aa";
const newId = "00000000-0000-4000-8000-0000000000bb";
const unknownId = "00000000-0000-4000-8000-0000000000ff";
const repositoryId = "00000000-0000-4000-8000-000000000001";
const otherRepositoryId = "00000000-0000-4000-8000-000000000002";
const at = new Date("2026-12-06T12:00:00Z");
const page = { offset: 0, limit: 10 };

// The publications into the distributions, by actorId when hello was uploaded.
const publicationsIn = (...distributions: Array<string>) =>
  distributions.map((distribution) => ({
    distribution,
    createdBy: actorId,
    createdAt: "2026-01-01T00:00:00Z",
  }));

// A package of the repository, published into bookworm.
const hello: PackageRecord = {
  id: "00000000-0000-4000-8000-000000000011",
  repositoryId,
  name: "hello",
  version: "2.10-3",
  architecture: "amd64",
  filename: "hello_2.10-3_amd64.deb",
  size: 100,
  sha256: "a".repeat(64),
  summary: "greets",
  description: "",
  maintainer: "",
  homepage: "",
  distributions: ["bookworm"],
  publications: publicationsIn("bookworm"),
  createdBy: actorId,
  createdAt: "2026-01-01T00:00:00Z",
};
const helloOld: PackageRecord = {
  ...hello,
  id: "00000000-0000-4000-8000-000000000012",
  version: "2.9-1",
  sha256: "b".repeat(64),
  distributions: [],
  publications: [],
};
const helloArm: PackageRecord = {
  ...hello,
  id: "00000000-0000-4000-8000-000000000013",
  architecture: "arm64",
  sha256: "c".repeat(64),
  distributions: ["bookworm", "trixie"],
  publications: publicationsIn("bookworm", "trixie"),
};
const agent: PackageRecord = {
  ...hello,
  id: "00000000-0000-4000-8000-000000000014",
  name: "agent",
  version: "1.0",
  architecture: "all",
  sha256: "d".repeat(64),
  distributions: ["trixie"],
  publications: publicationsIn("trixie"),
};
const elsewhere: PackageRecord = {
  ...hello,
  id: "00000000-0000-4000-8000-000000000015",
  repositoryId: otherRepositoryId,
  sha256: "e".repeat(64),
};

function storeOf(packages: Array<PackageRecord> = [helloOld, hello, helloArm, agent, elsewhere]) {
  return createPackagesStore({
    packages,
    actorId: () => actorId,
    now: () => at,
    newId: () => newId,
  });
}

const ids = (packages: ReadonlyArray<PackageRecord>) => packages.map(({ id }) => id);

const upload = (size: number, sha256: string): Upload => ({ format: "deb", size, sha256 });

describe("createPackagesStore", () => {
  it("starts with the fixed packages", () => {
    const store = createPackagesStore({ actorId: () => actorId });
    const [first] = fixedPackages;

    expect(store.get(first.repositoryId, first.id)).toEqual({ ok: true, value: first });
  });

  it("lists a repository's packages by name, then version newest first, then architecture", () => {
    const { data, pagination } = storeOf().list(repositoryId, page);

    expect(ids(data)).toEqual([agent.id, hello.id, helloArm.id, helloOld.id]);
    expect(pagination).toEqual({ offset: 0, limit: 10, nextOffset: null });
  });

  it("returns the packages of all repositories, as copies", () => {
    const store = storeOf();
    const all = store.all();
    store.publish(repositoryId, helloOld.id, "trixie");

    expect(all).toEqual([helloOld, hello, helloArm, agent, elsewhere]);
  });

  it("cuts a page after filtering out the packages that visible drops", () => {
    const { data, pagination } = storeOf().list(
      repositoryId,
      { offset: 0, limit: 2 },
      {},
      (pkg) => pkg.id !== agent.id,
    );

    expect(ids(data)).toEqual([hello.id, helloArm.id]);
    expect(pagination.nextOffset).toBe(2);
  });

  it("filters by exact name, architecture and distribution", () => {
    const store = storeOf();

    expect(ids(store.list(repositoryId, page, { name: "hello" }).data)).toEqual([
      hello.id,
      helloArm.id,
      helloOld.id,
    ]);
    expect(ids(store.list(repositoryId, page, { name: "hell" }).data)).toEqual([]);
    expect(ids(store.list(repositoryId, page, { architecture: "arm64" }).data)).toEqual([
      helloArm.id,
    ]);
    expect(ids(store.list(repositoryId, page, { distribution: "trixie" }).data)).toEqual([
      agent.id,
      helloArm.id,
    ]);
    expect(
      ids(store.list(repositoryId, page, { name: "hello", distribution: "bookworm" }).data),
    ).toEqual([hello.id, helloArm.id]);
  });

  it("gets a package only from its own repository", () => {
    const store = storeOf();

    expect(store.get(repositoryId, hello.id)).toEqual({ ok: true, value: hello });
    expect(store.get(otherRepositoryId, hello.id)).toMatchObject({
      ok: false,
      problem: { status: 404, type: "https://pkgsilo/problems/package-not-found" },
    });
    expect(store.get(repositoryId, unknownId)).toMatchObject({ ok: false });
  });

  it("returns copies that its changes don't reach", () => {
    const store = storeOf();
    const before = store.get(repositoryId, helloOld.id);
    store.publish(repositoryId, helloOld.id, "trixie");

    expect(before).toEqual({ ok: true, value: helloOld });
  });

  it("derives an upload's package from its size, without storing it", () => {
    const store = storeOf([]);
    const candidate = store.derive(repositoryId, upload(42, "f".repeat(64)));

    expect(derivePackage(upload(42, ""))).toEqual({
      name: "upload",
      version: "1.0-42",
      architecture: "amd64",
    });
    expect(derivePackage({ format: "rpm", size: 42, sha256: "" }).architecture).toBe("x86_64");
    expect(candidate).toMatchObject({
      id: newId,
      repositoryId,
      name: "upload",
      version: "1.0-42",
      filename: "upload_1.0-42_amd64.deb",
      size: 42,
      sha256: "f".repeat(64),
      distributions: [],
      createdBy: actorId,
      createdAt: at.toISOString(),
    });
    expect(store.list(repositoryId, page).data).toEqual([]);
  });

  it("stores an upload, published into each distribution once, in order", () => {
    const store = storeOf([]);
    const candidate = store.derive(repositoryId, upload(42, "f".repeat(64)));
    const result = store.upload(candidate, ["trixie", "bookworm", "trixie"]);

    const publication = { createdBy: actorId, createdAt: at.toISOString() };
    const stored = {
      ...candidate,
      distributions: ["bookworm", "trixie"],
      publications: [
        { distribution: "bookworm", ...publication },
        { distribution: "trixie", ...publication },
      ],
    };
    expect(result).toEqual({ ok: true, value: { package: stored, created: true } });
    expect(store.get(repositoryId, newId)).toEqual({ ok: true, value: stored });
  });

  it("publishes the same bytes uploaded again, and answers package-exists for other bytes", () => {
    const store = storeOf([]);
    store.upload(store.derive(repositoryId, upload(42, "f".repeat(64))), ["bookworm"]);

    const again = store.upload(
      { ...store.derive(repositoryId, upload(42, "f".repeat(64))), id: unknownId },
      ["trixie"],
    );
    expect(again).toMatchObject({
      ok: true,
      value: { created: false, package: { id: newId, distributions: ["bookworm", "trixie"] } },
    });
    expect(store.upload(store.derive(repositoryId, upload(42, "0".repeat(64))), [])).toMatchObject({
      ok: false,
      problem: { status: 409, type: "https://pkgsilo/problems/package-exists" },
    });
    expect(store.list(repositoryId, page).data).toHaveLength(1);
  });

  it("keeps the same package in another repository apart", () => {
    const store = storeOf([]);
    store.upload(store.derive(repositoryId, upload(42, "f".repeat(64))), []);

    const result = store.upload(
      { ...store.derive(otherRepositoryId, upload(42, "0".repeat(64))), id: unknownId },
      [],
    );
    expect(result).toMatchObject({ ok: true, value: { created: true } });
  });

  it("removes a package with its publications", () => {
    const store = storeOf();

    expect(store.remove(repositoryId, hello.id)).toEqual({ ok: true, value: undefined });
    expect(store.get(repositoryId, hello.id)).toMatchObject({ ok: false });
    expect(store.remove(repositoryId, hello.id)).toMatchObject({
      ok: false,
      problem: { status: 404 },
    });
    expect(store.remove(otherRepositoryId, helloArm.id)).toMatchObject({ ok: false });
  });

  it("publishes idempotently, keeping the distributions sorted", () => {
    const store = storeOf();

    expect(store.publish(repositoryId, hello.id, "trixie")).toEqual({ ok: true, value: undefined });
    expect(store.publish(repositoryId, hello.id, "trixie")).toEqual({ ok: true, value: undefined });
    expect(store.publish(repositoryId, hello.id, "a-first")).toEqual({
      ok: true,
      value: undefined,
    });
    const result = store.get(repositoryId, hello.id);

    expect(result.ok && result.value.distributions).toEqual(["a-first", "bookworm", "trixie"]);
    expect(store.publish(repositoryId, unknownId, "trixie")).toMatchObject({
      ok: false,
      problem: { status: 404 },
    });
  });

  it("records who published and when, which publishing again keeps", () => {
    const store = storeOf();
    store.publish(repositoryId, hello.id, "bookworm");
    store.publish(repositoryId, hello.id, "trixie");
    const result = store.get(repositoryId, hello.id);

    expect(result.ok && result.value.publications).toEqual([
      ...publicationsIn("bookworm"),
      { distribution: "trixie", createdBy: actorId, createdAt: at.toISOString() },
    ]);
  });

  it("unpublishes, and answers package-not-published for a distribution without the package", () => {
    const store = storeOf();

    expect(store.unpublish(repositoryId, helloArm.id, "bookworm")).toEqual({
      ok: true,
      value: undefined,
    });
    expect(store.unpublish(repositoryId, helloArm.id, "bookworm")).toMatchObject({
      ok: false,
      problem: { status: 404, type: "https://pkgsilo/problems/package-not-published" },
    });
    const result = store.get(repositoryId, helloArm.id);
    expect(result.ok && result.value.distributions).toEqual(["trixie"]);
    expect(result.ok && result.value.publications).toEqual(publicationsIn("trixie"));
  });

  it("publishes and unpublishes several packages in one step", () => {
    const store = storeOf();

    expect(
      store.updatePublications(repositoryId, {
        distribution: "bookworm",
        publish: [hello.id],
        unpublish: [helloArm.id],
      }),
    ).toEqual({ ok: true, value: undefined });
    const published = store.get(repositoryId, hello.id);
    const unpublished = store.get(repositoryId, helloArm.id);
    expect(published.ok && published.value.distributions).toContain("bookworm");
    expect(unpublished.ok && unpublished.value.distributions).toEqual(["trixie"]);
  });

  it("changes nothing when one of several packages is missing or isn't published", () => {
    const store = storeOf();
    const before = store.all();

    expect(
      store.updatePublications(repositoryId, {
        distribution: "sid",
        publish: [hello.id, unknownId],
        unpublish: [],
      }),
    ).toMatchObject({ problem: { type: "https://pkgsilo/problems/package-not-found" } });
    expect(
      store.updatePublications(repositoryId, {
        distribution: "sid",
        publish: [hello.id],
        unpublish: [helloArm.id],
      }),
    ).toMatchObject({ problem: { type: "https://pkgsilo/problems/package-not-published" } });
    expect(store.all()).toEqual(before);
  });

  it("drops a deleted repository's packages", () => {
    const store = storeOf();
    store.removeRepository(repositoryId);

    expect(store.list(repositoryId, page).data).toEqual([]);
    expect(ids(store.list(otherRepositoryId, page).data)).toEqual([elsewhere.id]);
  });

  it("drops a deleted distribution's publications, keeping the packages", () => {
    const store = storeOf();
    store.removeDistribution(repositoryId, "bookworm");

    expect(store.list(repositoryId, page, { distribution: "bookworm" }).data).toEqual([]);
    expect(store.list(repositoryId, page).data).toHaveLength(4);
    const result = store.get(otherRepositoryId, elsewhere.id);
    expect(result.ok && result.value.distributions).toEqual(["bookworm"]);
  });
});
