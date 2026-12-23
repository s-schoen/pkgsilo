import { fieldRules } from "@/mocks/identities-store.ts";
import { fixedPolicies } from "@/mocks/policies-data.ts";
import { badRequest, invalidBody, memberPointer } from "@/mocks/problems.ts";
import { pageOf } from "@/mocks/requests.ts";

import type { Pagination } from "@/api/gen/client/model/pagination.ts";
import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { ValidationError } from "@/api/gen/client/model/validationError.ts";
import type { StoreResult } from "@/mocks/problems.ts";
import type { PageRequest } from "@/mocks/requests.ts";

export type PolicyPage = { data: Array<PolicyResponse>; pagination: Pagination };

// The fields of a create or replace request, and of a merge patch, as the request's JSON holds
// them: the store checks them, as the API does, so they may be of any type.
type PolicyBody = Record<string, unknown>;

// The policies, as the API stores them, in the order of creation. Who may do what, the handlers
// check (policies-handlers.ts).
export type PoliciesStore = {
  // A page of the policies, oldest first: with visible, only those that it keeps, and with name,
  // only the one with exactly that name, before the page is cut.
  list: (
    page: PageRequest,
    visible?: (policy: PolicyResponse) => boolean,
    name?: string,
  ) => PolicyPage;
  get: (id: string) => StoreResult<PolicyResponse>;
  // The problem of an invalid body of a create or replace (partial false) or of a merge patch
  // (partial true), which the write would answer, if any: the API checks the body first, before
  // the policy and what the actor may set. Whether the source is valid Cedar, the write checks.
  check: (body: PolicyBody, partial: boolean) => Problem | undefined;
  create: (body: PolicyBody) => StoreResult<PolicyResponse>;
  replace: (id: string, body: PolicyBody) => StoreResult<PolicyResponse>;
  patch: (id: string, body: PolicyBody) => StoreResult<PolicyResponse>;
  remove: (id: string) => StoreResult<undefined>;
};

export type PoliciesStoreOptions = {
  // The policies that the store starts with: fixedPolicies by default.
  policies?: ReadonlyArray<PolicyResponse>;
  // The identity whose changes the store records in createdBy and updatedBy: the signed-in one,
  // which a sign-in changes.
  actorId: () => string;
  // The time of a change: the clock by default.
  now?: () => Date;
  // The id of a new policy: a random UUID by default.
  newId?: () => string;
};

// The problems of the API's policies (feature/policy/api/errors.go), with their details.
export const policyNotFound: Problem = {
  type: "https://pkgsilo/problems/policy-not-found",
  title: "Policy not found",
  status: 404,
  detail: "The policy does not exist.",
};

const policyNameTaken: Problem = {
  type: "https://pkgsilo/problems/policy-name-taken",
  title: "Policy name taken",
  status: 409,
  detail: "The policy name is already taken.",
};

// The 422 of a source that the API can't save, with the reason in its detail.
function invalidPolicy(reason: string): Problem {
  return {
    type: "https://pkgsilo/problems/invalid-policy",
    title: "Invalid policy",
    status: 422,
    detail: `The policy is invalid: ${reason}`,
  };
}

// The largest source of one policy, in bytes (MaxSourceBytes, feature/policy/service).
export const maxSourceBytes = 16 << 10;

// A Cedar statement's start: only the server can check Cedar, so the mock API takes any source
// that has one.
const statementPattern = /\b(?:permit|forbid)\s*\(/;

// The reason why the API wouldn't save source, if any: its size, then whether it holds a statement.
function sourceProblem(source: string): Problem | undefined {
  if (new TextEncoder().encode(source).length > maxSourceBytes) {
    return invalidPolicy(`the source is larger than ${String(maxSourceBytes)} bytes`);
  }
  if (!statementPattern.test(source)) {
    return invalidPolicy("the source holds no permit or forbid statement");
  }
  return undefined;
}

const fieldDetail = {
  name: fieldRules.displayName,
  source: (value: string) => (value === "" ? "cannot be blank" : undefined),
};

type Field = keyof typeof fieldDetail;
const fields: ReadonlyArray<Field> = ["name", "source"];

// The problem of body's fields, if any. A field of the wrong type is a 400, as the API can't decode
// it; a missing field of a create or replace, and a merge patch's null, which would remove a field
// that a policy can't lack, are blank. The rules of a name (NameRules, feature/policy/service) are
// those of an identity's display name.
function validate(body: PolicyBody, partial: boolean): Problem | undefined {
  const errors: Array<ValidationError> = [];
  for (const field of fields) {
    const value = body[field];
    if (value !== undefined && value !== null && typeof value !== "string") {
      return badRequest;
    }
    if (partial && value === undefined) {
      continue;
    }
    const detail = fieldDetail[field](typeof value === "string" ? value : "");
    if (detail !== undefined) {
      errors.push({ pointer: memberPointer(field), detail });
    }
  }
  return errors.length === 0 ? undefined : invalidBody(errors);
}

// An in-memory store of policies that answers as the API's policies do, for the mock API of
// `task ui:dev:mock`. Every persona may read every field, so no field is ever absent.
export function createPoliciesStore(options: PoliciesStoreOptions): PoliciesStore {
  const { actorId, now = () => new Date(), newId = () => crypto.randomUUID() } = options;
  const policies = new Map<string, PolicyResponse>(
    (options.policies ?? fixedPolicies).map((policy) => [policy.id, { ...policy }]),
  );

  // Names are unique, case-sensitive.
  const isTaken = (name: string, exceptId?: string) =>
    [...policies.values()].some((policy) => policy.name === name && policy.id !== exceptId);

  // Applies body's checked fields to the policy id, as actorId at now. A patch without fields
  // changes nothing, as the API's doesn't. The API checks the source before the name's uniqueness.
  const write = (id: string, body: PolicyBody): StoreResult<PolicyResponse> => {
    const current = policies.get(id);
    if (current === undefined) {
      return { ok: false, problem: policyNotFound };
    }
    const name = typeof body.name === "string" ? body.name : undefined;
    const source = typeof body.source === "string" ? body.source : undefined;
    if (name === undefined && source === undefined) {
      return { ok: true, value: { ...current } };
    }
    const problem =
      sourceProblem(source ?? current.source ?? "") ??
      (name !== undefined && isTaken(name, id) ? policyNameTaken : undefined);
    if (problem !== undefined) {
      return { ok: false, problem };
    }
    const changed: PolicyResponse = {
      ...current,
      name: name ?? current.name,
      source: source ?? current.source,
      updatedBy: actorId(),
      updatedAt: now().toISOString(),
    };
    policies.set(id, changed);
    return { ok: true, value: { ...changed } };
  };

  // The write of body to the policy id, or the problem of an invalid body.
  const checkedWrite = (id: string, body: PolicyBody, partial: boolean) => {
    const problem = validate(body, partial);
    return problem === undefined ? write(id, body) : { ok: false as const, problem };
  };

  return {
    list: (page, visible = () => true, name) =>
      pageOf(
        [...policies.values()]
          .filter((policy) => visible(policy))
          .filter((policy) => name === undefined || policy.name === name)
          .map((policy) => ({ ...policy })),
        page,
      ),

    get: (id) => {
      const policy = policies.get(id);
      return policy === undefined
        ? { ok: false, problem: policyNotFound }
        : { ok: true, value: { ...policy } };
    },

    check: validate,

    create: (body) => {
      const invalid = validate(body, false);
      if (invalid !== undefined) {
        return { ok: false, problem: invalid };
      }
      const name = String(body.name);
      const source = String(body.source);
      const problem = sourceProblem(source) ?? (isTaken(name) ? policyNameTaken : undefined);
      if (problem !== undefined) {
        return { ok: false, problem };
      }
      const at = now().toISOString();
      const policy: PolicyResponse = {
        id: newId(),
        name,
        source,
        createdBy: actorId(),
        updatedBy: actorId(),
        createdAt: at,
        updatedAt: at,
      };
      policies.set(policy.id, policy);
      return { ok: true, value: { ...policy } };
    },

    replace: (id, body) => checkedWrite(id, body, false),

    patch: (id, body) => checkedWrite(id, body, true),

    remove: (id) =>
      policies.delete(id) ? { ok: true, value: undefined } : { ok: false, problem: policyNotFound },
  };
}
