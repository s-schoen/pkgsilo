import { badRequest, invalidBody, memberPointer } from "@/mocks/problems.ts";
import { fixedDistributions, fixedRepositories } from "@/mocks/repositories-data.ts";
import { pageOf } from "@/mocks/requests.ts";

import type { DistributionResponse } from "@/api/gen/client/model/distributionResponse.ts";
import type { Pagination } from "@/api/gen/client/model/pagination.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";
import type { ValidationError } from "@/api/gen/client/model/validationError.ts";
import type { StoreResult } from "@/mocks/problems.ts";
import type { DistributionRecord } from "@/mocks/repositories-data.ts";
import type { PageRequest } from "@/mocks/requests.ts";

export type RepositoryPage = { data: Array<RepositoryResponse>; pagination: Pagination };
export type DistributionPage = { data: Array<DistributionResponse>; pagination: Pagination };

// The fields of a create or replace request, and of a merge patch, as the request's JSON holds
// them: the store checks them, as the API does, so they may be of any type.
type RepositoryBody = Record<string, unknown>;

// The kind of a write's body: a create sets every field; a replace the description and the
// signing key, emptying the description and unlinking the key that it leaves out; a merge patch
// only those it holds.
export type RepositoryWrite = "create" | "replace" | "patch";

// The kind of a write's body of a distribution: a create sets its name and may set its limit of
// versions, a merge patch only the limit.
export type DistributionWrite = "create" | "patch";

// The repositories and their distributions, as the API stores them, in the order of creation. Who
// may do what, the handlers check (repositories-handlers.ts).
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
  // Deletes the repository with this id and its distributions.
  remove: (id: string) => StoreResult<undefined>;
  // Whether a repository links the signing key with this id, which the key's delete refuses.
  linksSigningKey: (signingKeyId: string) => boolean;
  // A page of the repository's distributions, in the order they were created.
  listDistributions: (repositoryId: string, page: PageRequest) => StoreResult<DistributionPage>;
  // The problem of an invalid body of a distribution's write, which it would answer, if any.
  checkDistribution: (body: RepositoryBody, write: DistributionWrite) => Problem | undefined;
  createDistribution: (
    repositoryId: string,
    body: RepositoryBody,
  ) => StoreResult<DistributionResponse>;
  getDistribution: (repositoryId: string, name: string) => StoreResult<DistributionResponse>;
  // Changes the distribution's limit of versions, which removes no packages.
  patchDistribution: (
    repositoryId: string,
    name: string,
    body: RepositoryBody,
  ) => StoreResult<DistributionResponse>;
  // The names of the repository's distributions, in the order they were created; none for a
  // missing repository.
  distributionNames: (repositoryId: string) => Array<string>;
  // How many versions of each package the distribution keeps, 0 for all; 0 for a missing one.
  maxVersions: (repositoryId: string, name: string) => number;
  removeDistribution: (repositoryId: string, name: string) => StoreResult<undefined>;
};

export type RepositoriesStoreOptions = {
  // The repositories that the store starts with: fixedRepositories by default.
  repositories?: ReadonlyArray<RepositoryResponse>;
  // Their distributions that the store starts with: fixedDistributions by default, and none with
  // repositories of the caller's.
  distributions?: ReadonlyArray<DistributionRecord>;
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

const distributionNameTaken: Problem = {
  type: "https://pkgsilo/problems/distribution-name-taken",
  title: "Distribution name taken",
  status: 409,
  detail: "The repository already has a distribution with this name.",
};

export const distributionNotFound: Problem = {
  type: "https://pkgsilo/problems/distribution-not-found",
  title: "Distribution not found",
  status: 404,
  detail: "The repository has no distribution with this name.",
};

// The rules of the service (feature/repository/service), with the messages of its validation.
const namePattern = /^[a-z0-9]+(?:[._-][a-z0-9]+)*$/;
const maxNameLength = 64;
const maxMaxVersions = 2147483647;
const formats: ReadonlyArray<string> = ["deb", "rpm"];
// A UUID, as the API decodes a signing key's id.
const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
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
  // An id that isn't a UUID is a body that the API can't decode, which validate answers.
  signingKeyId: () => undefined,
};

type Field = keyof typeof fieldRules;

// The fields of each write's body: the name and the format are fixed at creation, so a replace or a
// patch that sends them is a body that the API can't decode, as it rejects unknown members.
const writeFields: Record<RepositoryWrite, ReadonlyArray<Field>> = {
  create: ["name", "format", "description", "signingKeyId"],
  replace: ["description", "signingKeyId"],
  patch: ["description", "signingKeyId"],
};

// The fields that a write's body must hold: a create's name and format.
const requiredFields: ReadonlyArray<Field> = ["name", "format"];

// The problem of body's fields, if any. A member that the write doesn't take, or a field of the
// wrong type, is a 400, as the API can't decode it; a missing name or format of a create is blank;
// a merge patch's null, which would remove the description, can't be, while its null signing key
// unlinks it. A create's null member is one left out, as the API's optional member reads it. A
// signing key's id that isn't a UUID is a 400 too.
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
    if (field === "signingKeyId" && typeof value === "string" && !uuidPattern.test(value)) {
      return badRequest;
    }
    let detail: string | undefined;
    if (typeof value === "string") {
      detail = fieldRules[field](value);
    } else if (requiredFields.includes(field) && write === "create") {
      detail = "cannot be blank";
    } else if (value === null && write === "patch" && field !== "signingKeyId") {
      detail = "cannot be null";
    }
    if (detail !== undefined) {
      errors.push({ pointer: memberPointer(field), detail });
    }
  }
  return errors.length === 0 ? undefined : invalidBody(errors);
}

// What's wrong with a distribution's limit of versions, if anything.
function maxVersionsDetail(value: number | null): string | undefined {
  if (value === null) return "cannot be null";
  if (value < 0) return "must be no less than 0";
  return value > maxMaxVersions ? `must be no greater than ${maxMaxVersions}` : undefined;
}

// The problem of a distribution's body, if any: a create takes a name, with a repository name's
// rules, and both writes an optional limit of versions. A limit that isn't an integer is a body
// that the API can't decode.
function validateDistribution(body: RepositoryBody, write: DistributionWrite): Problem | undefined {
  const members = write === "create" ? ["name", "maxVersions"] : ["maxVersions"];
  if (Object.keys(body).some((member) => !members.includes(member))) {
    return badRequest;
  }
  const errors: Array<ValidationError> = [];
  const { name, maxVersions } = body;
  if (write === "create") {
    if (name !== undefined && name !== null && typeof name !== "string") {
      return badRequest;
    }
    const detail = typeof name === "string" ? fieldRules.name(name) : "cannot be blank";
    if (detail !== undefined) {
      errors.push({ pointer: memberPointer("name"), detail });
    }
  }
  if (maxVersions !== undefined) {
    if (
      maxVersions !== null &&
      (typeof maxVersions !== "number" || !Number.isInteger(maxVersions))
    ) {
      return badRequest;
    }
    const detail = maxVersionsDetail(maxVersions);
    if (detail !== undefined) {
      errors.push({ pointer: memberPointer("maxVersions"), detail });
    }
  }
  // The API sorts the errors by their pointers.
  errors.sort((a, b) => (a.pointer ?? "").localeCompare(b.pointer ?? ""));
  return errors.length === 0 ? undefined : invalidBody(errors);
}

// The distribution of a record, as the API answers it: without its repository.
function distributionOf(record: DistributionRecord): DistributionResponse {
  const { name, maxVersions, createdBy, updatedBy, createdAt, updatedAt } = record;
  return { name, maxVersions, createdBy, updatedBy, createdAt, updatedAt };
}

// The signing key that body links, null for none.
function signingKeyIdOf(body: RepositoryBody): string | null {
  return typeof body.signingKeyId === "string" ? body.signingKeyId : null;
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
  let distributions: Array<DistributionRecord> = (
    options.distributions ?? (options.repositories === undefined ? fixedDistributions : [])
  ).map((distribution) => ({ ...distribution }));

  const findDistribution = (repositoryId: string, name: string) =>
    distributions.find(
      (distribution) => distribution.repositoryId === repositoryId && distribution.name === name,
    );
  const hasDistribution = (repositoryId: string, name: string) =>
    findDistribution(repositoryId, name) !== undefined;

  // Names are unique across both formats.
  const isTaken = (name: string) =>
    [...repositories.values()].some((repository) => repository.name === name);

  // Writes the description and the signing key of the repository id, as actorId at now. A patch
  // that leaves both out changes nothing, as the API's doesn't; a replace that leaves the
  // description out empties it, and one that leaves the signing key out unlinks it.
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
    const sets = (field: Field) => kind === "replace" || body[field] !== undefined;
    if (!sets("description") && !sets("signingKeyId")) {
      return { ok: true, value: { ...current } };
    }
    const changed: RepositoryResponse = {
      ...current,
      description: sets("description")
        ? typeof body.description === "string"
          ? body.description
          : ""
        : current.description,
      signingKeyId: sets("signingKeyId") ? signingKeyIdOf(body) : current.signingKeyId,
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
        signingKeyId: signingKeyIdOf(body),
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

    remove: (id) => {
      if (!repositories.delete(id)) {
        return { ok: false, problem: repositoryNotFound };
      }
      distributions = distributions.filter((distribution) => distribution.repositoryId !== id);
      return { ok: true, value: undefined };
    },

    linksSigningKey: (signingKeyId) =>
      [...repositories.values()].some((repository) => repository.signingKeyId === signingKeyId),

    listDistributions: (repositoryId, page) => {
      if (!repositories.has(repositoryId)) {
        return { ok: false, problem: repositoryNotFound };
      }
      const listed = distributions
        .filter((distribution) => distribution.repositoryId === repositoryId)
        .map(distributionOf);
      return { ok: true, value: pageOf(listed, page) };
    },

    checkDistribution: validateDistribution,

    createDistribution: (repositoryId, body) => {
      const invalid = validateDistribution(body, "create");
      if (invalid !== undefined) {
        return { ok: false, problem: invalid };
      }
      if (!repositories.has(repositoryId)) {
        return { ok: false, problem: repositoryNotFound };
      }
      const name = String(body.name);
      if (hasDistribution(repositoryId, name)) {
        return { ok: false, problem: distributionNameTaken };
      }
      const at = now().toISOString();
      const distribution: DistributionRecord = {
        repositoryId,
        name,
        maxVersions: typeof body.maxVersions === "number" ? body.maxVersions : 0,
        createdBy: actorId(),
        updatedBy: actorId(),
        createdAt: at,
        updatedAt: at,
      };
      distributions.push(distribution);
      return { ok: true, value: distributionOf(distribution) };
    },

    getDistribution: (repositoryId, name) => {
      if (!repositories.has(repositoryId)) {
        return { ok: false, problem: repositoryNotFound };
      }
      const distribution = findDistribution(repositoryId, name);
      return distribution === undefined
        ? { ok: false, problem: distributionNotFound }
        : { ok: true, value: distributionOf(distribution) };
    },

    patchDistribution: (repositoryId, name, body) => {
      const invalid = validateDistribution(body, "patch");
      if (invalid !== undefined) {
        return { ok: false, problem: invalid };
      }
      if (!repositories.has(repositoryId)) {
        return { ok: false, problem: repositoryNotFound };
      }
      const distribution = findDistribution(repositoryId, name);
      if (distribution === undefined) {
        return { ok: false, problem: distributionNotFound };
      }
      // A patch that sets nothing changes nothing, as the API's doesn't.
      if (typeof body.maxVersions === "number") {
        distribution.maxVersions = body.maxVersions;
        distribution.updatedBy = actorId();
        distribution.updatedAt = now().toISOString();
      }
      return { ok: true, value: distributionOf(distribution) };
    },

    distributionNames: (repositoryId) =>
      distributions
        .filter((distribution) => distribution.repositoryId === repositoryId)
        .map(({ name }) => name),

    maxVersions: (repositoryId, name) =>
      distributions.find(
        (distribution) => distribution.repositoryId === repositoryId && distribution.name === name,
      )?.maxVersions ?? 0,

    removeDistribution: (repositoryId, name) => {
      if (!repositories.has(repositoryId)) {
        return { ok: false, problem: repositoryNotFound };
      }
      if (!hasDistribution(repositoryId, name)) {
        return { ok: false, problem: distributionNotFound };
      }
      distributions = distributions.filter(
        (distribution) => distribution.repositoryId !== repositoryId || distribution.name !== name,
      );
      return { ok: true, value: undefined };
    },
  };
}
