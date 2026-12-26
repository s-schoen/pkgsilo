import { http, HttpResponse } from "msw";

import { packageOverviewOf } from "@/mocks/package-overview.ts";
import { fixedDependencies } from "@/mocks/packages-data.ts";
import { createPackagesStore, packageNotFound } from "@/mocks/packages-store.ts";
import { isAllowed, packageActions } from "@/mocks/personas.ts";
import { forbiddenWith, invalidBody, memberPointer, problemResponse } from "@/mocks/problems.ts";
import { distributionNotFound, repositoryNotFound } from "@/mocks/repositories-store.ts";
import { parsePage, readBody } from "@/mocks/requests.ts";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { PackageRecord } from "@/mocks/packages-data.ts";
import type { PackagesStore } from "@/mocks/packages-store.ts";
import type { Actor } from "@/mocks/personas.ts";
import type { StoreResult } from "@/mocks/problems.ts";
import type { RepositoriesStore } from "@/mocks/repositories-store.ts";

const overviewPath = "*/api/v1/packages/overview";
const collectionPath = "*/api/v1/repositories/:id/packages";
const publicationsPath = `${collectionPath}/publications`;
const resourcePath = `${collectionPath}/:packageId`;
const dependenciesPath = `${resourcePath}/dependencies`;
const filePath = `${resourcePath}/file`;
const distributionPath = `${resourcePath}/distributions/:name`;

// The largest upload that the mock API takes: smaller than the API's MAX_PACKAGE_SIZE, so that a
// package-too-large is easy to see.
export const maxMockPackageSize = 1024 * 1024;

// The media types of an upload, and those of a package's file by format (feature/package/api).
const uploadMediaTypes = [
  "application/octet-stream",
  "application/vnd.debian.binary-package",
  "application/x-rpm",
];
const fileMediaTypes = { deb: "application/vnd.debian.binary-package", rpm: "application/x-rpm" };

const forbidden = forbiddenWith("The policies do not allow this action on the package.");

const unsupportedMediaType: Problem = {
  type: "about:blank",
  title: "Unsupported Media Type",
  status: 415,
  detail: `The Content-Type must be one of ${uploadMediaTypes.join(", ")}.`,
};

const packageTooLarge: Problem = {
  type: "https://pkgsilo/problems/package-too-large",
  title: "Package too large",
  status: 413,
  detail: "The package is larger than the largest package allowed.",
};

const emptyPackage: Problem = {
  type: "https://pkgsilo/problems/invalid-package",
  title: "Invalid package",
  status: 422,
  detail: "The file is empty.",
};

const bodyNotEmpty: Problem = {
  type: "about:blank",
  title: "Bad Request",
  status: 400,
  detail: "The request body must be empty.",
};

// The IDs that a member of an updatePublications body lists, none if it's absent.
function idsOf(value: unknown): Array<string> {
  return Array.isArray(value) ? value.map(String) : [];
}

type PackageParams = { id: string; packageId: string };
type DistributionParams = PackageParams & { name: string };

// The SHA-256 of bytes, in lowercase hex, as the API reports a package's.
async function sha256Of(bytes: ArrayBuffer): Promise<string> {
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", bytes));
  return [...digest].map((byte) => byte.toString(16).padStart(2, "0")).join("");
}

// The handlers of the package endpoints, for the mock API of `task ui:dev:mock`, as actor, over
// the packages of the repositories of repositories. They check in the API's order: the repository's
// read (repository-not-found), after the query or a publish's body (400), the package's read (package-not-found), the distribution, which
// every persona may read, then the action (403). Every package carries the actions that actor may
// do to it (allowedActions): the admin may do everything, the others only download.
//
// An upload checks its Content-Type (415), the repository, its size (package-too-large past
// maxMockPackageSize) and that it isn't empty (invalid-package), then package:create, the
// distributions named and the publishing into them, as the API does. The mock can't parse a
// package, so it derives one from the body's size (derivePackage): the same file again answers 200
// with the package it created, another one of the same size package-exists. A download answers as
// many zero bytes as the package's size.
//
// A publish or an upload into a distribution with a limit removes the versions past it, and answers
// version-too-old for one that it wouldn't keep (packages-store.ts).
//
// The package overview counts the packages that actor may read, as they are at the time now.
export function createPackagesHandlers(
  repositories: RepositoriesStore,
  actor: () => Actor,
  packages: PackagesStore = createPackagesStore({
    actorId: () => actor().id,
    maxVersions: repositories.maxVersions,
  }),
  now: () => Date = () => new Date(),
) {
  const allows = (action: string, id?: string) => isAllowed(actor(), action, id);
  // The names of the repository's distributions that actor may read.
  const distributionsOf = (repositoryId: string) =>
    allows("repository:readDistributions", repositoryId)
      ? repositories.distributionNames(repositoryId)
      : [];
  const toResponse = ({ repositoryId, ...pkg }: PackageRecord): PackageResponse => ({
    ...pkg,
    allowedActions: packageActions(
      actor(),
      pkg.id,
      distributionsOf(repositoryId),
      pkg.distributions,
    ),
  });

  // The repository id, unless it doesn't exist or actor may not read it.
  const readRepository = (id: string): StoreResult<RepositoryResponse> => {
    const repository = repositories.get(id);
    return repository.ok && allows("repository:read", id)
      ? repository
      : { ok: false, problem: repositoryNotFound };
  };

  // The package packageId of the repository id, unless either doesn't exist or actor may not read
  // it; and, if given, unless actor may not do action to it.
  const readPackage = (
    { id, packageId }: PackageParams,
    action?: string,
  ): StoreResult<PackageRecord> => {
    const repository = readRepository(id);
    if (!repository.ok) {
      return repository;
    }
    const pkg = packages.get(id, packageId);
    if (!pkg.ok || !allows("package:read", packageId)) {
      return { ok: false, problem: packageNotFound };
    }
    return action === undefined || allows(action, packageId)
      ? pkg
      : { ok: false, problem: forbidden };
  };

  // The problem of publishing pkg into each of distributions, if any: a distribution that the
  // repository lacks before any decision, then a denied one.
  const checkPublish = (
    pkg: PackageRecord,
    distributions: ReadonlyArray<string>,
    action = "package:publish",
  ): Problem | undefined => {
    const names = distributionsOf(pkg.repositoryId);
    if (distributions.some((name) => !names.includes(name))) {
      return distributionNotFound;
    }
    return distributions.length === 0 || allows(action, pkg.id) ? undefined : forbidden;
  };

  return [
    http.get(overviewPath, () => {
      const { data } = repositories.list({ offset: 0, limit: Infinity }, ({ id }) =>
        allows("repository:read", id),
      );
      const readable = packages.all().filter(({ id }) => allows("package:read", id));
      return HttpResponse.json({
        data: packageOverviewOf(
          data.map(({ id }) => id),
          readable,
          now(),
        ),
      });
    }),

    http.get<{ id: string }>(collectionPath, ({ params, request }) => {
      const url = new URL(request.url);
      const page = parsePage(url);
      if (!page.ok) {
        return problemResponse(page.problem);
      }
      const repository = readRepository(params.id);
      if (!repository.ok) {
        return problemResponse(repository.problem);
      }
      const filter = {
        name: url.searchParams.get("name") ?? undefined,
        architecture: url.searchParams.get("architecture") ?? undefined,
        distribution: url.searchParams.get("distribution") ?? undefined,
      };
      const { data, pagination } = packages.list(params.id, page.value, filter, (pkg) =>
        allows("package:read", pkg.id),
      );
      return HttpResponse.json({ data: data.map(toResponse), pagination });
    }),

    http.post<{ id: string }>(collectionPath, async ({ params, request }) => {
      const mediaType = (request.headers.get("Content-Type") ?? "").split(";")[0].trim();
      if (!uploadMediaTypes.includes(mediaType.toLowerCase())) {
        return problemResponse(unsupportedMediaType);
      }
      const repository = readRepository(params.id);
      if (!repository.ok) {
        return problemResponse(repository.problem);
      }
      const body = await request.arrayBuffer();
      if (body.byteLength > maxMockPackageSize) {
        return problemResponse(packageTooLarge);
      }
      if (body.byteLength === 0) {
        return problemResponse(emptyPackage);
      }
      const format = repository.value.format ?? "deb";
      const candidate = packages.derive(params.id, {
        format,
        size: body.byteLength,
        sha256: await sha256Of(body),
      });
      if (!allows("package:create", candidate.id)) {
        return problemResponse(forbidden);
      }
      const distributions = [...new Set(new URL(request.url).searchParams.getAll("distribution"))];
      const problem = checkPublish(candidate, distributions);
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = packages.upload(candidate, distributions);
      if (!result.ok) {
        return problemResponse(result.problem);
      }
      const data = toResponse(result.value.package);
      if (!result.value.created) {
        return HttpResponse.json({ data });
      }
      const location = `${new URL(request.url).pathname}/${data.id}`;
      return HttpResponse.json({ data }, { status: 201, headers: { Location: location } });
    }),

    http.post<{ id: string }>(publicationsPath, async ({ params, request }) => {
      const body = await readBody(request);
      if (!body.ok) {
        return problemResponse(body.problem);
      }
      const distribution = String(body.value["distribution"]);
      const publish = idsOf(body.value["publish"]);
      const unpublish = idsOf(body.value["unpublish"]);
      if (publish.length === 0 && unpublish.length === 0) {
        return problemResponse(
          invalidBody([
            {
              pointer: memberPointer("publish"),
              detail: "must hold an ID, unless unpublish does",
            },
            {
              pointer: memberPointer("unpublish"),
              detail: "must hold an ID, unless publish does",
            },
          ]),
        );
      }
      if (unpublish.some((id) => publish.includes(id))) {
        return problemResponse(
          invalidBody([
            {
              pointer: memberPointer("unpublish"),
              detail: "must not hold an ID that publish holds too",
            },
          ]),
        );
      }
      const repository = readRepository(params.id);
      if (!repository.ok) {
        return problemResponse(repository.problem);
      }
      // Every check runs before anything changes: every read, then the distribution and the actions.
      const changes = [
        ...publish.map((packageId) => ({ packageId, action: "package:publish" })),
        ...unpublish.map((packageId) => ({ packageId, action: "package:unpublish" })),
      ].map(({ packageId, action }) => ({
        pkg: readPackage({ id: params.id, packageId }),
        action,
      }));
      for (const { pkg } of changes) {
        if (!pkg.ok) {
          return problemResponse(pkg.problem);
        }
      }
      for (const { pkg, action } of changes) {
        const problem = pkg.ok ? checkPublish(pkg.value, [distribution], action) : undefined;
        if (problem !== undefined) {
          return problemResponse(problem);
        }
      }
      const result = packages.updatePublications(params.id, { distribution, publish, unpublish });
      return result.ok ? new HttpResponse(null, { status: 204 }) : problemResponse(result.problem);
    }),

    http.get<PackageParams>(resourcePath, ({ params }) => {
      const pkg = readPackage(params);
      return pkg.ok
        ? HttpResponse.json({ data: toResponse(pkg.value) })
        : problemResponse(pkg.problem);
    }),

    http.delete<PackageParams>(resourcePath, ({ params }) => {
      const pkg = readPackage(params, "package:delete");
      if (!pkg.ok) {
        return problemResponse(pkg.problem);
      }
      const result = packages.remove(params.id, params.packageId);
      return result.ok ? new HttpResponse(null, { status: 204 }) : problemResponse(result.problem);
    }),

    http.get<PackageParams>(dependenciesPath, ({ params }) => {
      const pkg = readPackage(params, "package:readDependencies");
      return pkg.ok
        ? HttpResponse.json({ data: { dependencies: fixedDependencies.get(pkg.value.id) ?? [] } })
        : problemResponse(pkg.problem);
    }),

    http.get<PackageParams>(filePath, ({ params }) => {
      const pkg = readPackage(params, "package:download");
      if (!pkg.ok) {
        return problemResponse(pkg.problem);
      }
      const format = repositories.get(params.id);
      const { filename, size } = pkg.value;
      return new HttpResponse(new Uint8Array(size), {
        headers: {
          "Content-Type": fileMediaTypes[format.ok ? (format.value.format ?? "deb") : "deb"],
          "Content-Disposition": `attachment; filename="${filename}"`,
          "Content-Length": String(size),
        },
      });
    }),

    http.put<DistributionParams>(distributionPath, async ({ params, request }) => {
      if ((await request.arrayBuffer()).byteLength > 0) {
        return problemResponse(bodyNotEmpty);
      }
      const pkg = readPackage(params);
      if (!pkg.ok) {
        return problemResponse(pkg.problem);
      }
      const problem = checkPublish(pkg.value, [params.name]);
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = packages.publish(params.id, params.packageId, params.name);
      return result.ok ? new HttpResponse(null, { status: 204 }) : problemResponse(result.problem);
    }),

    http.delete<DistributionParams>(distributionPath, ({ params }) => {
      const pkg = readPackage(params);
      if (!pkg.ok) {
        return problemResponse(pkg.problem);
      }
      const problem = checkPublish(pkg.value, [params.name], "package:unpublish");
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = packages.unpublish(params.id, params.packageId, params.name);
      return result.ok ? new HttpResponse(null, { status: 204 }) : problemResponse(result.problem);
    }),
  ];
}
