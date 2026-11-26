import { fixedAPIKeys } from "@/mocks/credentials-data.ts";
import { fieldRules } from "@/mocks/identities-store.ts";
import { badRequest, invalidBody, memberPointer } from "@/mocks/problems.ts";

import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { ValidationError } from "@/api/gen/client/model/validationError.ts";
import type { APIKeyRecord } from "@/mocks/credentials-data.ts";
import type { StoreResult } from "@/mocks/problems.ts";

// A new API key and its key, which no other answer holds.
export type CreatedAPIKey = { record: APIKeyRecord; key: string };

// The API keys of identities, as the API stores them, in the order of creation. Who may do what,
// the handlers check (api-keys-handlers.ts).
export type APIKeysStore = {
  // The API keys of the identity with this id, oldest first.
  list: (identityId: string) => Array<APIKeyRecord>;
  // The API key with this id of the identity with identityId, if it has one.
  get: (identityId: string, id: string) => APIKeyRecord | undefined;
  // The problem of a CreateKeyRequest's invalid body, which create would answer, if any: the API
  // checks the body first, before the identity and what the actor may set.
  check: (body: Record<string, unknown>) => Problem | undefined;
  // Creates an API key of the identity with identityId from a CreateKeyRequest's body, as the
  // identity with createdBy, or answers the problem of an invalid body.
  create: (
    identityId: string,
    body: Record<string, unknown>,
    createdBy: string,
  ) => StoreResult<CreatedAPIKey>;
  // Removes the API key with this id of the identity with identityId, and reports whether it had it.
  remove: (identityId: string, id: string) => boolean;
};

export type APIKeysStoreOptions = {
  // The API keys that the store starts with: fixedAPIKeys by default.
  keys?: ReadonlyArray<APIKeyRecord>;
  // The time of a change: the clock by default.
  now?: () => Date;
  // The id of a new API key: a random UUID by default.
  newId?: () => string;
  // The key of a new API key: a random one of the API's form by default.
  newKey?: () => string;
};

// The characters of rand.Text, which the API's keys are made of: base32's alphabet.
const keyAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";

// A random key as the API generates one: psk_ and two rand.Text, 52 random characters.
function randomKey(): string {
  const random = crypto.getRandomValues(new Uint8Array(52));
  return `psk_${Array.from(random, (byte) => keyAlphabet[byte % keyAlphabet.length]).join("")}`;
}

// The length of a key's suffix, which tells which API key it is.
const keySuffixLength = 4;

// The errors of a CreateKeyRequest's body at now: name follows the display name's rules, and
// expiresAt, if present, must be in the future. A member of the wrong type is a 400, as the API
// can't decode it.
function validate(body: Record<string, unknown>, now: Date): StoreResult<Date | null> {
  const { name, expiresAt } = body;
  const isTime = typeof expiresAt === "string" && !Number.isNaN(Date.parse(expiresAt));
  if ((name !== undefined && typeof name !== "string") || (expiresAt != null && !isTime)) {
    return { ok: false, problem: badRequest };
  }
  const errors: Array<ValidationError> = [];
  const nameError = fieldRules.displayName(typeof name === "string" ? name : "");
  if (nameError !== undefined) {
    errors.push({ pointer: memberPointer("name"), detail: nameError });
  }
  const expiry = isTime ? new Date(expiresAt) : null;
  if (expiry !== null && expiry.getTime() <= now.getTime()) {
    errors.push({ pointer: memberPointer("expiresAt"), detail: "must be in the future" });
  }
  return errors.length > 0
    ? { ok: false, problem: invalidBody(errors) }
    : { ok: true, value: expiry };
}

// An in-memory store of API keys for the mock API of `task ui:dev:mock`.
export function createAPIKeysStore(options: APIKeysStoreOptions = {}): APIKeysStore {
  const { now = () => new Date(), newId = () => crypto.randomUUID(), newKey = randomKey } = options;
  const keys = new Map(
    (options.keys ?? fixedAPIKeys(now())).map((key) => [key.id, { ...key }] as const),
  );

  return {
    check: (body) => {
      const result = validate(body, now());
      return result.ok ? undefined : result.problem;
    },

    list: (identityId) =>
      [...keys.values()].filter((key) => key.identityId === identityId).map((key) => ({ ...key })),

    get: (identityId, id) => {
      const key = keys.get(id);
      return key?.identityId === identityId ? { ...key } : undefined;
    },

    create: (identityId, body, createdBy) => {
      const at = now();
      const expiresAt = validate(body, at);
      if (!expiresAt.ok) {
        return expiresAt;
      }
      const key = newKey();
      const record: APIKeyRecord = {
        id: newId(),
        identityId,
        name: String(body.name),
        keySuffix: key.slice(-keySuffixLength),
        expiresAt: expiresAt.value?.toISOString() ?? null,
        lastUsedAt: null,
        createdBy,
        createdAt: at.toISOString(),
      };
      keys.set(record.id, record);
      return { ok: true, value: { record: { ...record }, key } };
    },

    remove: (identityId, id) => keys.get(id)?.identityId === identityId && keys.delete(id),
  };
}
