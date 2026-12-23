import { fixedIdentities } from "@/mocks/identities-data.ts";
import { identityNotFound, invalidBody, memberPointer } from "@/mocks/problems.ts";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { Pagination } from "@/api/gen/client/model/pagination.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { ValidationError } from "@/api/gen/client/model/validationError.ts";
import type { StoreResult } from "@/mocks/problems.ts";

export type IdentityPage = { data: Array<IdentityResponse>; pagination: Pagination };

// The fields of a create or replace request, and of a merge patch, as the request's JSON holds
// them: the store checks them, as the API does, so they may be of any type.
type IdentityBody = Record<string, unknown>;

export type IdentitiesStore = {
  // A page of the identities, oldest first: with username, only the one with exactly that
  // username, before the page is cut.
  list: (page: { offset: number; limit: number }, username?: string) => IdentityPage;
  get: (id: string) => StoreResult<IdentityResponse>;
  create: (body: IdentityBody) => StoreResult<IdentityResponse>;
  replace: (id: string, body: IdentityBody) => StoreResult<IdentityResponse>;
  patch: (id: string, body: IdentityBody) => StoreResult<IdentityResponse>;
  remove: (id: string) => StoreResult<undefined>;
};

export type IdentitiesStoreOptions = {
  // The identities that the store starts with: fixedIdentities by default.
  identities?: ReadonlyArray<IdentityResponse>;
  // The identity whose changes the store records in createdBy and updatedBy: the signed-in one,
  // which a sign-in changes.
  actorId: () => string;
  // The time of a change: the clock by default.
  now?: () => Date;
  // The id of a new identity: a random UUID by default.
  newId?: () => string;
};

// The problems of the API's identities (feature/identity/api, core/request), with their details.
const usernameTaken: Problem = {
  type: "https://pkgsilo/problems/username-taken",
  title: "Username taken",
  status: 409,
  detail: "The username is already taken.",
};

// The rules of the service (feature/identity/service), with the messages of its validation.
const usernamePattern = /^[a-z0-9]+(?:[._-][a-z0-9]+)*$/;
const controlCharacter = /\p{Cc}/u;

export const fieldRules = {
  username: (value: string) => {
    if (value === "") return "cannot be blank";
    if (value.length < 3 || value.length > 64) return "the length must be between 3 and 64";
    if (!usernamePattern.test(value)) {
      return "must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'";
    }
    return undefined;
  },
  displayName: (value: string) => {
    if (value === "") return "cannot be blank";
    if (value.trim() === "") return "must not be blank";
    if (controlCharacter.test(value)) return "must not contain control characters";
    // The u flag counts code points, as the API counts characters, not UTF-16 units.
    if (!/^[\s\S]{1,128}$/u.test(value)) return "the length must be between 1 and 128";
    return undefined;
  },
};

// Whether a replacement or a patch disables the identity: required in a replacement, and never
// null. The API can't create a disabled identity.
function validateDisabled(body: IdentityBody, required: boolean): Array<ValidationError> {
  const { disabled } = body;
  if (typeof disabled === "boolean" || (disabled === undefined && !required)) return [];
  const missing = disabled === undefined || disabled === null;
  const detail = missing ? (required ? "is required" : "cannot be null") : "must be a boolean";
  return [{ pointer: memberPointer("disabled"), detail }];
}

type Field = keyof typeof fieldRules;
const fields: ReadonlyArray<Field> = ["username", "displayName"];

// The errors of body's fields: required ones must be present; a present one must be a string that
// follows its rules. A merge patch's null would remove the field, which an identity can't lack.
function validate(body: IdentityBody, required: boolean): Array<ValidationError> {
  const errors: Array<ValidationError> = [];
  for (const field of fields) {
    const value = body[field];
    let detail: string | undefined;
    if (value === undefined) {
      detail = required ? "cannot be blank" : undefined;
    } else if (value === null) {
      detail = "cannot be blank";
    } else if (typeof value !== "string") {
      detail = "must be a string";
    } else {
      detail = fieldRules[field](value);
    }
    if (detail !== undefined) {
      errors.push({ pointer: memberPointer(field), detail });
    }
  }
  return errors;
}

// An in-memory store of identities that answers as the API's identities do, for the mock API of
// `task ui:dev:mock`. Every persona may read every field, so no field is ever absent; what a persona
// may write, the handlers check (identities-handlers.ts). It keeps the order of creation, as the
// API lists them.
export function createIdentitiesStore(options: IdentitiesStoreOptions): IdentitiesStore {
  const { actorId, now = () => new Date(), newId = () => crypto.randomUUID() } = options;
  const identities = new Map<string, IdentityResponse>(
    (options.identities ?? fixedIdentities).map((identity) => [identity.id, { ...identity }]),
  );

  const isTaken = (username: string, exceptId?: string) =>
    [...identities.values()].some(
      (identity) => identity.username === username && identity.id !== exceptId,
    );

  // Applies the checked fields of body to the identity id, as actorId at now.
  const write = (id: string, body: IdentityBody): StoreResult<IdentityResponse> => {
    const current = identities.get(id);
    if (current === undefined) {
      return { ok: false, problem: identityNotFound };
    }
    const changed: IdentityResponse = { ...current, updatedBy: actorId() };
    for (const field of fields) {
      const value = body[field];
      if (typeof value === "string") {
        changed[field] = value;
      }
    }
    if (changed.username !== undefined && isTaken(changed.username, id)) {
      return { ok: false, problem: usernameTaken };
    }
    changed.updatedAt = now().toISOString();
    if (typeof body.disabled === "boolean") {
      changed.disabled = body.disabled;
      // Disabling a disabled identity keeps the time that it was disabled at.
      changed.disabledAt = body.disabled ? (current.disabledAt ?? changed.updatedAt) : null;
    }
    identities.set(id, changed);
    return { ok: true, value: { ...changed } };
  };

  return {
    list: ({ offset, limit }, username) => {
      const all = [...identities.values()].filter(
        (identity) => username === undefined || identity.username === username,
      );
      const next = offset + limit;
      return {
        data: all.slice(offset, next).map((identity) => ({ ...identity })),
        pagination: { offset, limit, nextOffset: next < all.length ? next : null },
      };
    },

    get: (id) => {
      const identity = identities.get(id);
      return identity === undefined
        ? { ok: false, problem: identityNotFound }
        : { ok: true, value: { ...identity } };
    },

    create: (body) => {
      const errors = validate(body, true);
      if (errors.length > 0) {
        return { ok: false, problem: invalidBody(errors) };
      }
      const username = String(body.username);
      if (isTaken(username)) {
        return { ok: false, problem: usernameTaken };
      }
      const at = now().toISOString();
      const identity: IdentityResponse = {
        id: newId(),
        username,
        displayName: String(body.displayName),
        disabled: false,
        disabledAt: null,
        createdBy: actorId(),
        updatedBy: actorId(),
        createdAt: at,
        updatedAt: at,
      };
      identities.set(identity.id, identity);
      return { ok: true, value: { ...identity } };
    },

    // The API checks the body before it looks the identity up, as its handler decodes the body
    // before it calls the service.
    replace: (id, body) => {
      const errors = [...validateDisabled(body, true), ...validate(body, true)];
      return errors.length > 0 ? { ok: false, problem: invalidBody(errors) } : write(id, body);
    },

    patch: (id, body) => {
      const errors = [...validateDisabled(body, false), ...validate(body, false)];
      return errors.length > 0 ? { ok: false, problem: invalidBody(errors) } : write(id, body);
    },

    remove: (id) =>
      identities.delete(id)
        ? { ok: true, value: undefined }
        : { ok: false, problem: identityNotFound },
  };
}
