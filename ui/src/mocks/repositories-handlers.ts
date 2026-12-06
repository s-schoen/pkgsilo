import { http, HttpResponse } from "msw";

import { isAllowed, repositoryActions } from "@/mocks/personas.ts";
import { fieldsDenied, forbiddenWith, problemResponse } from "@/mocks/problems.ts";
import { repositoryNotFound } from "@/mocks/repositories-store.ts";
import { parsePage, readBody } from "@/mocks/requests.ts";

import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { Actor } from "@/mocks/personas.ts";
import type { StoreResult } from "@/mocks/problems.ts";
import type { RepositoriesStore, RepositoryWrite } from "@/mocks/repositories-store.ts";

const collectionPath = "*/api/v1/repositories";
const resourcePath = `${collectionPath}/:id`;
const distributionsPath = `${resourcePath}/distributions`;
const distributionPath = `${distributionsPath}/:name`;

// The listeners of a repository's and a distribution's deletion.
export type RepositoryDeletes = {
  repository?: (id: string) => void;
  distribution?: (repositoryId: string, name: string) => void;
};

const forbidden = forbiddenWith("The policies do not allow this action on the repository.");

// The fields that a create sets, and those that a replace or a patch sets: the name and the
// format are fixed at creation.
const createFields = ["name", "format", "description"] as const;
const updateFields = ["description"] as const;

// The handlers of the repository and distribution endpoints over repositories, for the mock API of
// `task ui:dev:mock`, as actor: every repository carries the actions that actor may do to it
// (allowedActions), a repository that actor may not read answers like a missing one, a delete that
// it may not do 403, a write of a field that it may not set fields-denied. They check in the API's
// order: the body, the repository, the fields, then the name's uniqueness, which the store checks.
// ?name= keeps only the repository with that name, as the API's filter does for an actor that may
// read the names, as every persona may. The distributions' endpoints check the repository first,
// then their action on it (repository:readDistributions, repository:createDistribution,
// repository:deleteDistribution). onDelete hears of each deleted repository and distribution, so
// that the packages go with them.
export function createRepositoriesHandlers(
  repositories: RepositoriesStore,
  actor: () => Actor,
  onDelete: RepositoryDeletes = {},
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
  // update), if any. A create sets only the fields its body holds; a replace sets every field,
  // even those its body lacks.
  const deniedFields = (
    body: Record<string, unknown>,
    write: RepositoryWrite,
    id?: string,
  ): Problem | undefined => {
    const verb = write === "create" ? "create" : "update";
    const fields = write === "create" ? createFields : updateFields;
    const denied = fields.filter(
      (field) =>
        (write === "replace" || (body[field] !== undefined && body[field] !== null)) &&
        !allows(`repository:${verb}:${field}`, id),
    );
    return denied.length === 0 ? undefined : fieldsDenied(denied);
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
      deniedFields(body.value, kind, id);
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
        repositories.check(body.value, "create") ?? deniedFields(body.value, "create");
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
        repositories.checkDistribution(body.value) ??
        checkRepository(params.id, "repository:createDistribution");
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
