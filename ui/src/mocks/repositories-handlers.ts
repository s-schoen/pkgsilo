import { http, HttpResponse } from "msw";

import { mockIndex } from "@/mocks/indexes-data.ts";
import { isAllowed, repositoryActions } from "@/mocks/personas.ts";
import { fieldsDenied, forbiddenWith, problemResponse } from "@/mocks/problems.ts";
import { distributionNotFound, repositoryNotFound } from "@/mocks/repositories-store.ts";
import { parsePage, readBody } from "@/mocks/requests.ts";
import { createSigningKeysStore } from "@/mocks/signing-keys-store.ts";

import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { Actor } from "@/mocks/personas.ts";
import type { StoreResult } from "@/mocks/problems.ts";
import type { RepositoriesStore, RepositoryWrite } from "@/mocks/repositories-store.ts";
import type { SigningKeysStore } from "@/mocks/signing-keys-store.ts";

const collectionPath = "*/api/v1/repositories";
const resourcePath = `${collectionPath}/:id`;
const distributionsPath = `${resourcePath}/distributions`;
const distributionPath = `${distributionsPath}/:name`;
const indexPath = `${distributionPath}/index`;

// The listeners of a repository's and a distribution's deletion.
export type RepositoryDeletes = {
  repository?: (id: string) => void;
  distribution?: (repositoryId: string, name: string) => void;
};

const forbidden = forbiddenWith(
  "The policies do not allow this action on the repository, or the use of its signing key.",
);

// The problems of a signing key that a write links (feature/repository/api/errors.go).
const signingKeyNotFound: Problem = {
  type: "https://pkgsilo/problems/signing-key-not-found",
  title: "Signing key not found",
  status: 404,
  detail: "The signing key that signingKeyId names does not exist.",
};

const signingKeyExpired: Problem = {
  type: "https://pkgsilo/problems/signing-key-expired",
  title: "Signing key expired",
  status: 422,
  detail:
    "The signing key that signingKeyId names has expired, so it can't sign the repository. Extend its expiry, or link another key.",
};

// The fields that a create sets, and those that a replace or a patch sets: the name and the
// format are fixed at creation.
const createFields = ["name", "format", "description", "signingKeyId"] as const;
const updateFields = ["description", "signingKeyId"] as const;

// The handlers of the repository and distribution endpoints over repositories, for the mock API of
// `task ui:dev:mock`, as actor: every repository carries the actions that actor may do to it
// (allowedActions), a repository that actor may not read answers like a missing one, a delete that
// it may not do 403, a write of a field that it may not set fields-denied. They check in the API's
// order: the body, the repository, the fields, then the name's uniqueness, which the store checks.
// ?name= keeps only the repository with that name, as the API's filter does for an actor that may
// read the names, as every persona may. The distributions' endpoints check the repository first,
// then their action on it (repository:readDistributions, repository:createDistribution,
// repository:updateDistribution, repository:deleteDistribution); a new distribution with a limit of
// versions needs repository:updateDistribution too. The index of a distribution and a patch need
// repository:readDistributions, and its denial answers like a missing distribution, as the API does.
// onDelete hears of each deleted repository and distribution, so that the packages go with them.
//
// A write that links a signing key other than the current one checks it after the fields, as the
// API does: a key in signingKeys that actor may not read answers signing-key-not-found, one that
// it may not use 403, an expired one signing-key-expired. Unlinking needs only the field action.
export function createRepositoriesHandlers(
  repositories: RepositoriesStore,
  actor: () => Actor,
  onDelete: RepositoryDeletes = {},
  signingKeys: SigningKeysStore = createSigningKeysStore({ actorId: () => actor().id }),
) {
  const allows = (action: string, id?: string) => isAllowed(actor(), action, id);
  const withActions = (repository: RepositoryResponse): RepositoryResponse => ({
    ...repository,
    allowedActions: repositoryActions(actor(), repository.id),
  });
  // The API's answer to a result: the repository in its envelope, or the problem.
  const repositoryResponse = (result: StoreResult<RepositoryResponse>) =>
    result.ok
      ? HttpResponse.json({ data: withActions(result.value) })
      : problemResponse(result.problem);

  // The problem of the repository id, unless it exists, actor may read it and, if given, do action.
  const checkRepository = (id: string, action?: string): Problem | undefined => {
    if (!repositories.get(id).ok || !allows("repository:read", id)) {
      return repositoryNotFound;
    }
    return action === undefined || allows(action, id) ? undefined : forbidden;
  };

  // The fields-denied of the fields that body sets but actor may not with verb (create or
  // update), if any. A create sets only the fields its body holds, a patch those too, its null
  // signing key included; a replace sets every field, even those its body lacks.
  const deniedFields = (
    body: Record<string, unknown>,
    write: RepositoryWrite,
    id?: string,
  ): Problem | undefined => {
    const verb = write === "create" ? "create" : "update";
    const fields = write === "create" ? createFields : updateFields;
    const denied = fields.filter(
      (field) =>
        (write === "replace" ||
          (write === "patch" ? body[field] !== undefined : body[field] != null)) &&
        !allows(`repository:${verb}:${field}`, id),
    );
    return denied.length === 0 ? undefined : fieldsDenied(denied);
  };

  // The problem of linking the signing key next to a repository that links current, if any: none
  // for unlinking or keeping the current key.
  const checkSigningKey = (
    current: string | null | undefined,
    next: unknown,
  ): Problem | undefined => {
    if (typeof next !== "string" || next === current) {
      return undefined;
    }
    if (!signingKeys.get(next).ok || !allows("signingkey:read", next)) {
      return signingKeyNotFound;
    }
    if (!allows("signingkey:use", next)) {
      return forbidden;
    }
    return signingKeys.isExpired(next) ? signingKeyExpired : undefined;
  };

  // The signing key that the repository id links, null for none.
  const linkedKey = (id: string) => {
    const repository = repositories.get(id);
    return repository.ok ? (repository.value.signingKeyId ?? null) : null;
  };

  // Writes body to the repository id with write, unless the body is invalid, the repository isn't
  // there or actor may not set its fields.
  const update = async (
    id: string,
    request: Request,
    kind: "replace" | "patch",
    write: (id: string, body: Record<string, unknown>) => StoreResult<RepositoryResponse>,
  ) => {
    const body = await readBody(request);
    if (!body.ok) {
      return problemResponse(body.problem);
    }
    const problem =
      repositories.check(body.value, kind) ??
      checkRepository(id) ??
      deniedFields(body.value, kind, id) ??
      checkSigningKey(linkedKey(id), body.value.signingKeyId);
    return problem === undefined
      ? repositoryResponse(write(id, body.value))
      : problemResponse(problem);
  };

  return [
    http.get(collectionPath, ({ request }) => {
      const url = new URL(request.url);
      const page = parsePage(url);
      if (!page.ok) {
        return problemResponse(page.problem);
      }
      const { data, pagination } = repositories.list(
        page.value,
        (repository) => allows("repository:read", repository.id),
        url.searchParams.get("name") ?? undefined,
      );
      return HttpResponse.json({ data: data.map(withActions), pagination });
    }),

    http.post(collectionPath, async ({ request }) => {
      const body = await readBody(request);
      if (!body.ok) {
        return problemResponse(body.problem);
      }
      const problem =
        repositories.check(body.value, "create") ??
        deniedFields(body.value, "create") ??
        checkSigningKey(null, body.value.signingKeyId);
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = repositories.create(body.value);
      if (!result.ok) {
        return problemResponse(result.problem);
      }
      const location = `${new URL(request.url).pathname}/${result.value.id}`;
      return HttpResponse.json(
        { data: withActions(result.value) },
        { status: 201, headers: { Location: location } },
      );
    }),

    http.get<{ id: string }>(resourcePath, ({ params }) => {
      const missing = checkRepository(params.id);
      return missing === undefined
        ? repositoryResponse(repositories.get(params.id))
        : problemResponse(missing);
    }),

    http.put<{ id: string }>(resourcePath, ({ params, request }) =>
      update(params.id, request, "replace", repositories.replace),
    ),

    http.patch<{ id: string }>(resourcePath, ({ params, request }) =>
      update(params.id, request, "patch", repositories.patch),
    ),

    http.delete<{ id: string }>(resourcePath, ({ params }) => {
      const problem = checkRepository(params.id, "repository:delete");
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = repositories.remove(params.id);
      if (!result.ok) {
        return problemResponse(result.problem);
      }
      onDelete.repository?.(params.id);
      return new HttpResponse(null, { status: 204 });
    }),

    http.get<{ id: string }>(distributionsPath, ({ params, request }) => {
      const page = parsePage(new URL(request.url));
      if (!page.ok) {
        return problemResponse(page.problem);
      }
      const problem = checkRepository(params.id, "repository:readDistributions");
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = repositories.listDistributions(params.id, page.value);
      return result.ok ? HttpResponse.json(result.value) : problemResponse(result.problem);
    }),

    http.post<{ id: string }>(distributionsPath, async ({ params, request }) => {
      const body = await readBody(request);
      if (!body.ok) {
        return problemResponse(body.problem);
      }
      const problem =
        repositories.checkDistribution(body.value, "create") ??
        checkRepository(params.id, "repository:createDistribution") ??
        // Setting a limit needs what changing it needs.
        (typeof body.value.maxVersions === "number" && body.value.maxVersions > 0
          ? checkRepository(params.id, "repository:updateDistribution")
          : undefined);
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = repositories.createDistribution(params.id, body.value);
      if (!result.ok) {
        return problemResponse(result.problem);
      }
      const location = `${new URL(request.url).pathname}/${result.value.name}`;
      return HttpResponse.json(
        { data: result.value },
        { status: 201, headers: { Location: location } },
      );
    }),

    http.get<{ id: string; name: string }>(distributionPath, ({ params }) => {
      const problem = checkRepository(params.id, "repository:readDistributions");
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = repositories.getDistribution(params.id, params.name);
      return result.ok
        ? HttpResponse.json({ data: result.value })
        : problemResponse(result.problem);
    }),

    http.patch<{ id: string; name: string }>(distributionPath, async ({ params, request }) => {
      const body = await readBody(request);
      if (!body.ok) {
        return problemResponse(body.problem);
      }
      const problem =
        repositories.checkDistribution(body.value, "patch") ??
        checkRepository(params.id) ??
        (allows("repository:readDistributions", params.id) ? undefined : distributionNotFound) ??
        checkRepository(params.id, "repository:updateDistribution");
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = repositories.patchDistribution(params.id, params.name, body.value);
      return result.ok
        ? HttpResponse.json({ data: result.value })
        : problemResponse(result.problem);
    }),

    http.get<{ id: string; name: string }>(indexPath, ({ params }) => {
      const repository = repositories.get(params.id);
      if (!repository.ok || !allows("repository:read", params.id)) {
        return problemResponse(repositoryNotFound);
      }
      const distribution = repositories.getDistribution(params.id, params.name);
      if (!distribution.ok || !allows("repository:readDistributions", params.id)) {
        return problemResponse(distributionNotFound);
      }
      const keyId = repository.value.signingKeyId ?? null;
      const key = keyId === null ? undefined : signingKeys.get(keyId);
      const signer =
        key?.ok === true && keyId !== null
          ? { id: keyId, fingerprint: key.value.fingerprint ?? "" }
          : null;
      return HttpResponse.json({
        data: mockIndex(repository.value, distribution.value, signer),
      });
    }),

    http.delete<{ id: string; name: string }>(distributionPath, ({ params }) => {
      const problem = checkRepository(params.id, "repository:deleteDistribution");
      if (problem !== undefined) {
        return problemResponse(problem);
      }
      const result = repositories.removeDistribution(params.id, params.name);
      if (!result.ok) {
        return problemResponse(result.problem);
      }
      onDelete.distribution?.(params.id, params.name);
      return new HttpResponse(null, { status: 204 });
    }),
  ];
}
