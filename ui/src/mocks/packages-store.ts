import { compareVersions, filenameOf, fixedPackages } from "@/mocks/packages-data.ts";
import { pageOf } from "@/mocks/requests.ts";

import type { Pagination } from "@/api/gen/client/model/pagination.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";
import type { PackageRecord, PublicationRecord } from "@/mocks/packages-data.ts";
import type { StoreResult } from "@/mocks/problems.ts";
import type { PageRequest } from "@/mocks/requests.ts";

export type PackagePage = { data: Array<PackageRecord>; pagination: Pagination };

// The filters of the API's list (A9): each keeps the packages whose field is exactly its value, or
// that are published in the distribution.
export type PackageFilter = { name?: string; architecture?: string; distribution?: string };

// A received upload: its repository's format, and its body's size and SHA-256.
export type Upload = { format: RepositoryResponseFormat; size: number; sha256: string };

// The outcome of an upload: the package, and whether it's new (201) or one with the same bytes
// that the repository had (200).
export type Uploaded = { package: PackageRecord; created: boolean };

// Which packages, by id, a distribution gets and loses in one step.
export type PublicationChange = {
  distribution: string;
  publish: ReadonlyArray<string>;
  unpublish: ReadonlyArray<string>;
};

// The packages of the repositories and their publications, as the API stores them, in the order
// they were uploaded. Whether a repository or a distribution exists, and who may do what, the
// handlers check (packages-handlers.ts).
export type PackagesStore = {
  // A page of the repository's packages in the API's order: by name, then by version newest
  // first, then by architecture. With visible, only those that it keeps, before the page is cut.
  list: (
    repositoryId: string,
    page: PageRequest,
    filter?: PackageFilter,
    visible?: (pkg: PackageRecord) => boolean,
  ) => PackagePage;
  // The packages of all repositories, in the order they were uploaded.
  all: () => Array<PackageRecord>;
  get: (repositoryId: string, id: string) => StoreResult<PackageRecord>;
  // The new package of upload into the repository, as derivePackage derives it, without storing
  // it: what the handlers decide package:create on.
  derive: (repositoryId: string, upload: Upload) => PackageRecord;
  // Stores candidate, a package that derive returned, published into the distributions, or
  // publishes the one with the same bytes into them instead; another package with the same name,
  // version and architecture is package-exists.
  upload: (candidate: PackageRecord, distributions: ReadonlyArray<string>) => StoreResult<Uploaded>;
  // Deletes the package and its publications.
  remove: (repositoryId: string, id: string) => StoreResult<undefined>;
  // Publishes the package into the distribution; publishing it again changes nothing,
  // not even who published it.
  publish: (repositoryId: string, id: string, distribution: string) => StoreResult<undefined>;
  // Takes the package out of the distribution, package-not-published if it isn't there.
  unpublish: (repositoryId: string, id: string, distribution: string) => StoreResult<undefined>;
  // Publishes the packages of publish into the distribution and takes those of unpublish out of it, as
  // publish and unpublish do for one, or changes nothing if one of them fails.
  updatePublications: (repositoryId: string, change: PublicationChange) => StoreResult<undefined>;
  // Drops the packages of a deleted repository.
  removeRepository: (repositoryId: string) => void;
  // Drops the publications of a deleted distribution; its packages stay in the pool.
  removeDistribution: (repositoryId: string, name: string) => void;
};

export type PackagesStoreOptions = {
  // The packages that the store starts with: fixedPackages by default.
  packages?: ReadonlyArray<PackageRecord>;
  // The identity that uploads and publishes: the signed-in one, which a sign-in changes.
  actorId: () => string;
  // The time of an upload or a publish: the clock by default.
  now?: () => Date;
  // The id of a new package: a random UUID by default.
  newId?: () => string;
};

// The problems of the API's packages (feature/package/api/errors.go), with their details.
export const packageNotFound: Problem = {
  type: "https://pkgsilo/problems/package-not-found",
  title: "Package not found",
  status: 404,
  detail: "The repository has no package with this ID.",
};

const packageExists: Problem = {
  type: "https://pkgsilo/problems/package-exists",
  title: "Package exists",
  status: 409,
  detail:
    "The repository already has a package with this name, version and architecture, but with other content. Packages are never overwritten: upload a new version.",
};

const packageNotPublished: Problem = {
  type: "https://pkgsilo/problems/package-not-published",
  title: "Package not published",
  status: 404,
  detail: "The package is not published in this distribution.",
};

// The architecture of an uploaded package, by format.
const uploadArchitectures: Record<RepositoryResponseFormat, string> = {
  deb: "amd64",
  rpm: "x86_64",
};

// The name, version and architecture of an upload's package. The mock can't parse packages, so it
// derives them from the body's size: the name `upload`, the version `1.0-<size>` and the
// format's usual architecture (amd64 or x86_64). Uploading the same file again answers 200, as the
// API does, and another file of the same size package-exists.
export function derivePackage({ format, size }: Upload) {
  return {
    name: "upload",
    version: `1.0-${String(size)}`,
    architecture: uploadArchitectures[format],
  };
}

// An in-memory store of packages that answers as the API's packages do, for the mock API of
// `task ui:dev:mock`. Every persona may read every field, so no field is ever absent.
export function createPackagesStore(options: PackagesStoreOptions): PackagesStore {
  const { actorId, now = () => new Date(), newId = () => crypto.randomUUID() } = options;
  let packages: Array<PackageRecord> = (options.packages ?? fixedPackages).map(copy);

  const find = (repositoryId: string, id: string) =>
    packages.find((pkg) => pkg.repositoryId === repositoryId && pkg.id === id);

  const lookup = (repositoryId: string, id: string): StoreResult<PackageRecord> => {
    const pkg = find(repositoryId, id);
    return pkg === undefined ? { ok: false, problem: packageNotFound } : { ok: true, value: pkg };
  };

  // Publishes pkg into the distributions that it isn't in yet, by the actor, now.
  const publishInto = (pkg: PackageRecord, distributions: ReadonlyArray<string>) => {
    const added = [...new Set(distributions)]
      .filter((distribution) => !pkg.distributions.includes(distribution))
      .map((distribution) => ({
        distribution,
        createdBy: actorId(),
        createdAt: now().toISOString(),
      }));
    setPublications(pkg, [...pkg.publications, ...added]);
  };

  const derive = (repositoryId: string, upload: Upload): PackageRecord => {
    const { name, version, architecture } = derivePackage(upload);
    return {
      id: newId(),
      repositoryId,
      name,
      version,
      architecture,
      filename: filenameOf(upload.format, name, version, architecture),
      size: upload.size,
      sha256: upload.sha256,
      summary: "uploaded to the mock API",
      description:
        "The mock API can't parse packages, so it derived this one from the file's size.",
      maintainer: "",
      homepage: "",
      distributions: [],
      publications: [],
      createdBy: actorId(),
      createdAt: now().toISOString(),
    };
  };

  return {
    list: (repositoryId, page, filter = {}, visible = () => true) =>
      pageOf(
        packages
          .filter((pkg) => pkg.repositoryId === repositoryId && visible(pkg))
          .filter(
            (pkg) =>
              (filter.name === undefined || pkg.name === filter.name) &&
              (filter.architecture === undefined || pkg.architecture === filter.architecture) &&
              (filter.distribution === undefined ||
                pkg.distributions.includes(filter.distribution)),
          )
          .toSorted(
            (a, b) =>
              a.name.localeCompare(b.name) ||
              compareVersions(b.version, a.version) ||
              a.architecture.localeCompare(b.architecture) ||
              a.version.localeCompare(b.version),
          )
          .map(copy),
        page,
      ),

    all: () => packages.map(copy),

    get: (repositoryId, id) => {
      const result = lookup(repositoryId, id);
      return result.ok ? { ok: true, value: copy(result.value) } : result;
    },

    derive,

    upload: (candidate, distributions) => {
      // Versions are stored in their canonical form, so equal ones are written alike.
      const existing = packages.find(
        (pkg) =>
          pkg.repositoryId === candidate.repositoryId &&
          pkg.name === candidate.name &&
          pkg.version === candidate.version &&
          pkg.architecture === candidate.architecture,
      );
      if (existing !== undefined) {
        if (existing.sha256 !== candidate.sha256) {
          return { ok: false, problem: packageExists };
        }
        publishInto(existing, distributions);
        return { ok: true, value: { package: copy(existing), created: false } };
      }
      const created = copy(candidate);
      publishInto(created, distributions);
      packages.push(created);
      return { ok: true, value: { package: copy(created), created: true } };
    },

    remove: (repositoryId, id) => {
      const result = lookup(repositoryId, id);
      if (!result.ok) {
        return result;
      }
      packages = packages.filter((pkg) => pkg !== result.value);
      return { ok: true, value: undefined };
    },

    publish: (repositoryId, id, distribution) => {
      const result = lookup(repositoryId, id);
      if (!result.ok) {
        return result;
      }
      publishInto(result.value, [distribution]);
      return { ok: true, value: undefined };
    },

    unpublish: (repositoryId, id, distribution) => {
      const result = lookup(repositoryId, id);
      if (!result.ok) {
        return result;
      }
      if (!result.value.distributions.includes(distribution)) {
        return { ok: false, problem: packageNotPublished };
      }
      unpublishFrom(result.value, distribution);
      return { ok: true, value: undefined };
    },

    updatePublications: (repositoryId, { distribution, publish, unpublish }) => {
      const missing = [...publish, ...unpublish].some((id) => find(repositoryId, id) === undefined);
      if (missing) {
        return { ok: false, problem: packageNotFound };
      }
      const isPublished = (id: string) =>
        find(repositoryId, id)?.distributions.includes(distribution) === true;
      if (!unpublish.every(isPublished)) {
        return { ok: false, problem: packageNotPublished };
      }
      for (const pkg of packages) {
        if (publish.includes(pkg.id)) {
          publishInto(pkg, [distribution]);
        } else if (unpublish.includes(pkg.id)) {
          unpublishFrom(pkg, distribution);
        }
      }
      return { ok: true, value: undefined };
    },

    removeRepository: (repositoryId) => {
      packages = packages.filter((pkg) => pkg.repositoryId !== repositoryId);
    },

    removeDistribution: (repositoryId, name) => {
      for (const pkg of packages) {
        if (pkg.repositoryId === repositoryId) {
          unpublishFrom(pkg, name);
        }
      }
    },
  };
}

// A copy of a package that a change of the store's doesn't reach.
function copy(pkg: PackageRecord): PackageRecord {
  return {
    ...pkg,
    distributions: [...pkg.distributions],
    publications: pkg.publications.map((publication) => ({ ...publication })),
  };
}

// Takes pkg out of the distribution.
function unpublishFrom(pkg: PackageRecord, distribution: string) {
  setPublications(
    pkg,
    pkg.publications.filter((publication) => publication.distribution !== distribution),
  );
}

// Sets the publications of pkg and its distributions, which name the same ones, both sorted by the
// distribution's name, as the API lists a package's.
function setPublications(pkg: PackageRecord, publications: ReadonlyArray<PublicationRecord>) {
  pkg.distributions = publications.map(({ distribution }) => distribution).toSorted();
  pkg.publications = pkg.distributions.flatMap((name) =>
    publications.filter(({ distribution }) => distribution === name),
  );
}
