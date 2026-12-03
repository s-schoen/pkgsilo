import { badRequest, invalidBody, memberPointer } from "@/mocks/problems.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";
import { pageOf } from "@/mocks/requests.ts";

import type { Pagination } from "@/api/gen/client/model/pagination.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";
import type { ValidationError } from "@/api/gen/client/model/validationError.ts";
import type { StoreResult } from "@/mocks/problems.ts";
import type { PageRequest } from "@/mocks/requests.ts";

export type RepositoryPage = { data: Array<RepositoryResponse>; pagination: Pagination };

// The fields of a create or replace request, and of a merge patch, as the request's JSON holds
// them: the store checks them, as the API does, so they may be of any type.
type RepositoryBody = Record<string, unknown>;

// The kind of a write's body: a create sets every field, a replace only the description, which it
// empties when the body leaves it out, and a merge patch only the description, if it sets it.
export type RepositoryWrite = "create" | "replace" | "patch";

// The repositories, as the API stores them, in the order of creation. Who may do what, the handlers
// check (repositories-handlers.ts).
export type RepositoriesStore = {
  // A page of the repositories, oldest first: with visible, only those that it keeps, and with
  // name, only the one with exactly that name, before the page is cut.
  list: (
    page: PageRequest,
    visible?: (repository: RepositoryResponse) => boolean,
    name?: string,
  ) => RepositoryPage;
  get: (id: string) => StoreResult<RepositoryResponse>;
  // The problem of an invalid body of a write, which it would answer, if any: the API checks the
  // body first, before the repository and what the actor may set.
  check: (body: RepositoryBody, write: RepositoryWrite) => Problem | undefined;
  create: (body: RepositoryBody) => StoreResult<RepositoryResponse>;
  replace: (id: string, body: RepositoryBody) => StoreResult<RepositoryResponse>;
  patch: (id: string, body: RepositoryBody) => StoreResult<RepositoryResponse>;
  remove: (id: string) => StoreResult<undefined>;
};

export type RepositoriesStoreOptions = {
  // The repositories that the store starts with: fixedRepositories by default.
  repositories?: ReadonlyArray<RepositoryResponse>;
  // The identity whose changes the store records in createdBy and updatedBy: the signed-in one,
  // which a sign-in changes.
  actorId: () => string;
  // The time of a change: the clock by default.
  now?: () => Date;
  // The id of a new repository: a random UUID by default.
  newId?: () => string;
};

// The problems of the API's repositories (feature/repository/api/errors.go), with their details.
export const repositoryNotFound: Problem = {
  type: "https://pkgsilo/problems/repository-not-found",
  title: "Repository not found",
  status: 404,
  detail: "The repository does not exist.",
};

const repositoryNameTaken: Problem = {
  type: "https://pkgsilo/problems/repository-name-taken",
  title: "Repository name taken",
  status: 409,
  detail: "The repository name is already taken.",
};

// The rules of the service (feature/repository/service), with the messages of its validation.
const namePattern = /^[a-z0-9]+(?:[._-][a-z0-9]+)*$/;
const maxNameLength = 64;
const formats: ReadonlyArray<string> = ["deb", "rpm"];
// A control character other than a tab or a line break.
const controlCharacter = /[^\P{Cc}\t\n\r]/u;

function isFormat(value: string): value is RepositoryResponseFormat {
  return formats.includes(value);
}

const fieldRules = {
  name: (value: string) => {
    if (value === "") return "cannot be blank";
    if (value.length > maxNameLength) return "the length must be between 1 and 64";
    if (!namePattern.test(value)) {
      return "must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'";
    }
    return undefined;
  },
  format: (value: string) => {
    if (value === "") return "cannot be blank";
    return isFormat(value) ? undefined : "must be one of deb and rpm";
  },
  description: (value: string) =>
    controlCharacter.test(value)
      ? "must not contain control characters other than tabs and line breaks"
      : undefined,
};

type Field = keyof typeof fieldRules;

// The fields of each write's body: the name and the format are fixed at creation, so a replace or a
// patch that sends them is a body that the API can't decode, as it rejects unknown members.
const writeFields: Record<RepositoryWrite, ReadonlyArray<Field>> = {
  create: ["name", "format", "description"],
  replace: ["description"],
  patch: ["description"],
};

// The fields that a write's body must hold: a create's name and format.
const requiredFields: ReadonlyArray<Field> = ["name", "format"];

// The problem of body's fields, if any. A member that the write doesn't take, or a field of the
// wrong type, is a 400, as the API can't decode it; a missing name or format of a create is blank;
// a merge patch's null, which would remove the description, can't be. A create's null description
// is one left out, as the API's optional member reads it.
function validate(body: RepositoryBody, write: RepositoryWrite): Problem | undefined {
  const fields = writeFields[write];
  if (Object.keys(body).some((member) => !fields.includes(member as Field))) {
    return badRequest;
  }
  const errors: Array<ValidationError> = [];
  for (const field of fields) {
    const value = body[field];
    if (value !== undefined && value !== null && typeof value !== "string") {
      return badRequest;
    }
    let detail: string | undefined;
    if (typeof value === "string") {
      detail = fieldRules[field](value);
    } else if (requiredFields.includes(field) && write === "create") {
      detail = "cannot be blank";
    } else if (value === null && write === "patch") {
      detail = "cannot be null";
    }
    if (detail !== undefined) {
      errors.push({ pointer: memberPointer(field), detail });
    }
  }
  return errors.length === 0 ? undefined : invalidBody(errors);
}

// An in-memory store of repositories that answers as the API's repositories do, for the mock API
// of `task ui:dev:mock`. Every persona may read every field, so no field is ever absent.
export function createRepositoriesStore(options: RepositoriesStoreOptions): RepositoriesStore {
  const { actorId, now = () => new Date(), newId = () => crypto.randomUUID() } = options;
  const repositories = new Map<string, RepositoryResponse>(
    (options.repositories ?? fixedRepositories).map((repository) => [
      repository.id,
      { ...repository },
    ]),
  );

  // Names are unique across both formats.
  const isTaken = (name: string) =>
    [...repositories.values()].some((repository) => repository.name === name);

  // Writes the description of the repository id, as actorId at now. A patch that leaves the
  // description out changes nothing, as the API's doesn't; a replace that leaves it out empties it.
  const write = (
    id: string,
    body: RepositoryBody,
    kind: "replace" | "patch",
  ): StoreResult<RepositoryResponse> => {
    const invalid = validate(body, kind);
    if (invalid !== undefined) {
      return { ok: false, problem: invalid };
    }
    const current = repositories.get(id);
    if (current === undefined) {
      return { ok: false, problem: repositoryNotFound };
    }
    const description = typeof body.description === "string" ? body.description : undefined;
    if (kind === "patch" && description === undefined) {
      return { ok: true, value: { ...current } };
    }
    const changed: RepositoryResponse = {
      ...current,
      description: description ?? "",
      updatedBy: actorId(),
      updatedAt: now().toISOString(),
    };
    repositories.set(id, changed);
    return { ok: true, value: { ...changed } };
  };

  return {
    list: (page, visible = () => true, name) =>
      pageOf(
        [...repositories.values()]
          .filter((repository) => visible(repository))
          .filter((repository) => name === undefined || repository.name === name)
          .map((repository) => ({ ...repository })),
        page,
      ),

    get: (id) => {
      const repository = repositories.get(id);
      return repository === undefined
        ? { ok: false, problem: repositoryNotFound }
        : { ok: true, value: { ...repository } };
    },

    check: validate,

    create: (body) => {
      const invalid = validate(body, "create");
      if (invalid !== undefined) {
        return { ok: false, problem: invalid };
      }
      const name = String(body.name);
      const format = String(body.format);
      if (!isFormat(format)) {
        return { ok: false, problem: badRequest };
      }
      if (isTaken(name)) {
        return { ok: false, problem: repositoryNameTaken };
      }
      const at = now().toISOString();
      const repository: RepositoryResponse = {
        id: newId(),
        name,
        format,
        description: typeof body.description === "string" ? body.description : "",
        createdBy: actorId(),
        updatedBy: actorId(),
        createdAt: at,
        updatedAt: at,
      };
      repositories.set(repository.id, repository);
      return { ok: true, value: { ...repository } };
    },

    replace: (id, body) => write(id, body, "replace"),

    patch: (id, body) => write(id, body, "patch"),

    remove: (id) =>
      repositories.delete(id)
        ? { ok: true, value: undefined }
        : { ok: false, problem: repositoryNotFound },
  };
}
