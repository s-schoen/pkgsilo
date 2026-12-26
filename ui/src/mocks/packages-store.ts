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
//
// Newly publishing a package into a distribution with a limit of versions (maxVersions) keeps the
// highest ones of its name and architecture there, as the API does: the others leave the
// distribution, and the store if no other one holds them. If a package to publish would be among
// those, the change is version-too-old, and changes nothing.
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
  // How many versions of each package a distribution of a repository keeps, 0 for all, which is the
  // default for every one.
  maxVersions?: (repositoryId: string, distribution: string) => number;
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

// The API's problem of a version that a distribution wouldn't keep, with its members of its own.
function versionTooOld(
  { name, version }: PackageRecord,
  distribution: string,
  maxVersions: number,
): Problem & { name: string; version: string; distribution: string; maxVersions: number } {
  return {
    type: "https://pkgsilo/problems/version-too-old",
    title: "Version too old",
    status: 409,
    detail: `The distribution ${distribution} keeps only the highest versions of each package, at most ${String(maxVersions)}, and ${name} ${version} would not be among them, so nothing was changed. Publish a higher version, or raise the distribution's maxVersions.`,
    name,
    version,
    distribution,
    maxVersions,
  };
}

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
  const {
    actorId,
    maxVersions = () => 0,
    now = () => new Date(),
    newId = () => crypto.randomUUID(),
  } = options;
  let packages: Array<PackageRecord> = (options.packages ?? fixedPackages).map(copy);

  const find = (repositoryId: string, id: string) =>
    packages.find((pkg) => pkg.repositoryId === repositoryId && pkg.id === id);

  const lookup = (repositoryId: string, id: string): StoreResult<PackageRecord> => {
    const pkg = find(repositoryId, id);
    return pkg === undefined ? { ok: false, problem: packageNotFound } : { ok: true, value: pkg };
  };

  // Runs change, and undoes what it did to the packages if it fails.
  const atomically = <T>(change: () => StoreResult<T>): StoreResult<T> => {
    const before = packages.map(copy);
    const result = change();
    if (!result.ok) {
      packages = before;
    }
    return result;
  };

  // The packages that the distribution holds past its limit, of the names and architectures of
  // published.
  const versionsPast = (
    repositoryId: string,
    distribution: string,
    published: ReadonlyArray<PackageRecord>,
  ): Array<PackageRecord> => {
    const limit = maxVersions(repositoryId, distribution);
    if (limit === 0) {
      return [];
    }
    const held = packages
      .filter(
        (pkg) => pkg.repositoryId === repositoryId && pkg.distributions.includes(distribution),
      )
      .toSorted(compareAsListed);
    const affected = held.filter((pkg) => published.some((other) => isSamePackage(pkg, other)));
    return affected.filter(
      (pkg, index) =>
        affected.slice(0, index).filter((higher) => isSamePackage(higher, pkg)).length >= limit,
    );
  };

  // Publishes requested, packages of the repository, into the distributions that they aren't in
  // yet, by the actor, now, and applies the limits of those. The caller undoes it if it fails.
  const publishAll = (
    repositoryId: string,
    requested: ReadonlyArray<PackageRecord>,
    distributions: ReadonlyArray<string>,
  ): StoreResult<undefined> => {
    const removed = new Set<PackageRecord>();
    for (const distribution of new Set(distributions)) {
      const published = requested.filter((pkg) => !pkg.distributions.includes(distribution));
      for (const pkg of published) {
        setPublications(pkg, [
          ...pkg.publications,
          { distribution, createdBy: actorId(), createdAt: now().toISOString() },
        ]);
      }
      const past = versionsPast(repositoryId, distribution, published);
      const tooOld = past.find((pkg) => requested.includes(pkg));
      if (tooOld !== undefined) {
        const limit = maxVersions(repositoryId, distribution);
        return { ok: false, problem: versionTooOld(tooOld, distribution, limit) };
      }
      for (const pkg of past) {
        unpublishFrom(pkg, distribution);
        removed.add(pkg);
      }
    }
    packages = packages.filter((pkg) => !removed.has(pkg) || pkg.distributions.length > 0);
    return { ok: true, value: undefined };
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
          .toSorted(compareAsListed)
          .map(copy),
        page,
      ),

    all: () => packages.map(copy),

    get: (repositoryId, id) => {
      const result = lookup(repositoryId, id);
      return result.ok ? { ok: true, value: copy(result.value) } : result;
    },

    derive,

    upload: (candidate, distributions) =>
      atomically(() => {
        const { repositoryId } = candidate;
        // Versions are stored in their canonical form, so equal ones are written alike.
        const existing = packages.find(
          (pkg) =>
            pkg.repositoryId === repositoryId &&
            pkg.version === candidate.version &&
            isSamePackage(pkg, candidate),
        );
        if (existing !== undefined && existing.sha256 !== candidate.sha256) {
          return { ok: false, problem: packageExists };
        }
        const pkg = existing ?? copy(candidate);
        if (existing === undefined) {
          packages.push(pkg);
        }
        const result = publishAll(repositoryId, [pkg], distributions);
        return result.ok
          ? { ok: true, value: { package: copy(pkg), created: existing === undefined } }
          : result;
      }),

    remove: (repositoryId, id) => {
      const result = lookup(repositoryId, id);
      if (!result.ok) {
        return result;
      }
      packages = packages.filter((pkg) => pkg !== result.value);
      return { ok: true, value: undefined };
    },

    publish: (repositoryId, id, distribution) =>
      atomically(() => {
        const result = lookup(repositoryId, id);
        return result.ok ? publishAll(repositoryId, [result.value], [distribution]) : result;
      }),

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
      // The limit applies to what the distribution would hold after the whole change.
      return atomically(() => {
        for (const pkg of packages.filter(({ id }) => unpublish.includes(id))) {
          unpublishFrom(pkg, distribution);
        }
        const requested = packages.filter(({ id }) => publish.includes(id));
        return publishAll(repositoryId, requested, [distribution]);
      });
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

// The API's order of packages: by name, then by version newest first, then by architecture.
function compareAsListed(a: PackageRecord, b: PackageRecord): number {
  return (
    a.name.localeCompare(b.name) ||
    compareVersions(b.version, a.version) ||
    a.architecture.localeCompare(b.architecture) ||
    a.version.localeCompare(b.version)
  );
}

// Whether two packages of a repository are versions of the same one, which a limit counts together.
function isSamePackage(a: PackageRecord, b: PackageRecord): boolean {
  return a.name === b.name && a.architecture === b.architecture;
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
