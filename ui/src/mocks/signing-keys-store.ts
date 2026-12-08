import { badRequest, invalidBody, memberPointer } from "@/mocks/problems.ts";
import { pageOf } from "@/mocks/requests.ts";
import { fixedSigningKeys, placeholderArmor } from "@/mocks/signing-keys-data.ts";

import type { Pagination } from "@/api/gen/client/model/pagination.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";
import type { ValidationError } from "@/api/gen/client/model/validationError.ts";
import type { StoreResult } from "@/mocks/problems.ts";
import type { PageRequest } from "@/mocks/requests.ts";
import type { SigningKeyRecord } from "@/mocks/signing-keys-data.ts";

export type SigningKeyPage = { data: Array<SigningKeyResponse>; pagination: Pagination };

// The members of a request's body, as its JSON holds them: the store checks them, as the API does,
// so they may be of any type.
type SigningKeyBody = Record<string, unknown>;

// The kind of a write's body: a generation or an import makes a key; a replace sets every settable
// field, emptying the description and clearing the expiry that it leaves out; a merge patch sets
// only those it holds.
export type SigningKeyWrite = "generate" | "import" | "replace" | "patch";

// The signing keys, as the API stores them, in the order of creation. Who may do what, the handlers
// check (signing-keys-handlers.ts). No key that the store returns holds its private key: only
// exportKey reveals it.
export type SigningKeysStore = {
  // A page of the keys, oldest first: with visible, only those that it keeps, and with name, only
  // the one with exactly that name, before the page is cut.
  list: (
    page: PageRequest,
    visible?: (key: SigningKeyResponse) => boolean,
    name?: string,
  ) => SigningKeyPage;
  get: (id: string) => StoreResult<SigningKeyResponse>;
  // The problem of an invalid body of a write, which it would answer, if any: the API checks the
  // body first, before the key and what the actor may set.
  check: (body: SigningKeyBody, write: SigningKeyWrite) => Problem | undefined;
  generate: (body: SigningKeyBody) => StoreResult<SigningKeyResponse>;
  importKey: (body: SigningKeyBody) => StoreResult<SigningKeyResponse>;
  replace: (id: string, body: SigningKeyBody) => StoreResult<SigningKeyResponse>;
  patch: (id: string, body: SigningKeyBody) => StoreResult<SigningKeyResponse>;
  // Deletes the key with this id, unless a repository links it.
  remove: (id: string) => StoreResult<undefined>;
  // The armored private key of the key with this id, as an export answers it.
  exportKey: (id: string) => StoreResult<string>;
  // Whether the key with this id can no longer sign, as a repository's link checks it; a missing
  // key hasn't expired.
  isExpired: (id: string) => boolean;
};

export type SigningKeysStoreOptions = {
  // The keys that the store starts with: fixedSigningKeys by default.
  keys?: ReadonlyArray<SigningKeyRecord>;
  // Whether a repository links the key with this id, which its delete refuses: none by default.
  isLinked?: (id: string) => boolean;
  // The identity whose changes the store records in createdBy and updatedBy: the signed-in one,
  // which a sign-in changes.
  actorId: () => string;
  // The time of a change, and the one that decides which keys expired: the clock by default.
  now?: () => Date;
  // The id of a new key: a random UUID by default.
  newId?: () => string;
};

// The problems of the API's signing keys (feature/signingkey/api/errors.go), with their details.
export const signingKeyNotFound: Problem = {
  type: "https://pkgsilo/problems/signing-key-not-found",
  title: "Signing key not found",
  status: 404,
  detail: "The signing key does not exist.",
};

const signingKeyNameTaken: Problem = {
  type: "https://pkgsilo/problems/signing-key-name-taken",
  title: "Signing key name taken",
  status: 409,
  detail: "The signing key name is already taken.",
};

const signingKeyExists: Problem = {
  type: "https://pkgsilo/problems/signing-key-exists",
  title: "Signing key exists",
  status: 409,
  detail: "A signing key with the same fingerprint already exists.",
};

const signingKeyInUse: Problem = {
  type: "https://pkgsilo/problems/signing-key-in-use",
  title: "Signing key in use",
  status: 409,
  detail:
    "The signing key signs a repository. Link the repositories to another key, or unlink them, first.",
};

// The fields of a key that its creation and its changes stamp.
type Stamps = Pick<SigningKeyRecord, "createdBy" | "updatedBy" | "createdAt" | "updatedAt">;

// The 422 of an imported text that isn't a key that can sign repositories, with the reason that
// core/openpgp gives.
function invalidSigningKey(reason: string): Problem {
  return {
    type: "https://pkgsilo/problems/invalid-signing-key",
    title: "Invalid signing key",
    status: 422,
    detail: `invalid OpenPGP key: ${reason}`,
  };
}

// The 422 of a new expiry that isn't in the future, which the service answers after the fields'
// check.
const invalidExpiry = invalidBody([
  {
    pointer: memberPointer("expiresAt"),
    detail: "must be in the future, and within the 136 years that a key can last",
  },
]);

// The rules of the service (feature/signingkey/service/types.go), with the messages of its
// validation.
const namePattern = /^[a-z0-9]+(?:[._-][a-z0-9]+)*$/;
const maxNameLength = 64;
const maxUserNameLength = 128;
const maxUserEmailLength = 254;
// A control character other than a tab or a line break, and any control character.
const controlCharacterButWhitespace = /[^\P{Cc}\t\n\r]/u;
const controlCharacter = /\p{Cc}/u;
// An address such as releases@example.org: what the mock takes for a valid one.
const emailPattern = /^[^\s@<>()",;]+@[^\s@<>()",;]+\.[^\s@<>()",;]+$/;
// A time in RFC 3339, as the API decodes one.
const timePattern = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/;

// The length of value in code points, as Go's utf8.RuneCountInString counts it.
const runeLength = (value: string) => Array.from(value).length;

const fieldRules = {
  name: (value: string) => {
    if (value === "") return "cannot be blank";
    if (value.length > maxNameLength) return "the length must be between 1 and 64";
    if (!namePattern.test(value)) {
      return "must consist of lowercase letters and digits, optionally separated by single '.', '_' or '-'";
    }
    return undefined;
  },
  description: (value: string) =>
    controlCharacterButWhitespace.test(value)
      ? "must not contain control characters other than tabs and line breaks"
      : undefined,
  userName: (value: string) => {
    if (value === "") return "cannot be blank";
    if (runeLength(value) > maxUserNameLength) return "the length must be between 1 and 128";
    if (value.trim() === "") return "cannot be blank";
    if (controlCharacter.test(value)) return "must not contain control characters";
    if (/[<>()]/.test(value)) return "must not contain '<', '>', '(' or ')'";
    return undefined;
  },
  userEmail: (value: string) => {
    if (value === "") return "cannot be blank";
    if (runeLength(value) > maxUserEmailLength) return "the length must be between 1 and 254";
    return emailPattern.test(value) ? undefined : "must be a valid email address";
  },
  privateKey: (value: string) => (value === "" ? "cannot be blank" : undefined),
  passphrase: () => undefined,
  // A time's syntax is checked when the body is read; a generation's must be in the future, which a
  // replace or a patch checks only for a new expiry, after the fields (invalidExpiry).
  expiresAt: () => undefined,
};

type Member = keyof typeof fieldRules;

// The members of each write's body: a member that the write doesn't take is a body that the API
// can't decode, as it rejects unknown members.
const writeMembers: Record<SigningKeyWrite, ReadonlyArray<Member>> = {
  generate: ["name", "description", "userName", "userEmail", "expiresAt"],
  import: ["name", "description", "privateKey", "passphrase"],
  replace: ["name", "description", "expiresAt"],
  patch: ["name", "description", "expiresAt"],
};

// The members that a write's body must hold.
const requiredMembers: Record<SigningKeyWrite, ReadonlyArray<Member>> = {
  generate: ["name", "userName"],
  import: ["name", "privateKey"],
  replace: ["name"],
  patch: [],
};

// The time that value, a member's string, holds, to the second, the precision of a key's times, if
// it's a time in RFC 3339.
function parseTime(value: string): Date | undefined {
  if (!timePattern.test(value)) {
    return undefined;
  }
  const ms = Date.parse(value);
  return Number.isNaN(ms) ? undefined : new Date(Math.floor(ms / 1000) * 1000);
}

// A time as the API answers it: in UTC, to the second.
function formatTime(time: Date): string {
  return time.toISOString().replace(/\.\d{3}Z$/, "Z");
}

// The problem of body's members, if any. A member that the write doesn't take, or one of the wrong
// type or a time that doesn't parse, is a 400, as the API can't decode it; a missing required
// member is blank; a merge patch's null name or description can't be, while its null expiry means
// never. Elsewhere, a null member is one left out, as the API reads it. A generation's expiry must
// be in the future.
function validate(body: SigningKeyBody, write: SigningKeyWrite, now: Date): Problem | undefined {
  const members = writeMembers[write];
  if (Object.keys(body).some((member) => !members.includes(member as Member))) {
    return badRequest;
  }
  const errors: Array<ValidationError> = [];
  for (const member of members) {
    const value = body[member];
    if (value !== undefined && value !== null && typeof value !== "string") {
      return badRequest;
    }
    let detail: string | undefined;
    if (member === "expiresAt" && typeof value === "string") {
      const time = parseTime(value);
      if (time === undefined) {
        return badRequest;
      }
      if (write === "generate" && time <= now) {
        detail = "must be in the future";
      }
    } else if (typeof value === "string") {
      detail = fieldRules[member](value);
    } else if (requiredMembers[write].includes(member)) {
      detail = "cannot be blank";
    } else if (value === null && write === "patch" && member !== "expiresAt") {
      detail = "cannot be null";
    }
    if (detail !== undefined) {
      errors.push({ pointer: memberPointer(member), detail });
    }
  }
  return errors.length === 0 ? undefined : invalidBody(errors);
}

// A fingerprint of 40 uppercase hex digits that text determines: five FNV-1a hashes of it, each
// with another seed. The mock's stand-in for an OpenPGP fingerprint.
function fingerprintOf(text: string): string {
  let digits = "";
  for (let seed = 0; seed < 5; seed++) {
    let hash = 0x811c9dc5 ^ seed;
    for (let i = 0; i < text.length; i++) {
      hash = Math.imul(hash ^ text.charCodeAt(i), 0x01000193);
    }
    digits += (hash >>> 0).toString(16).padStart(8, "0");
  }
  return digits.toUpperCase();
}

const armorBegin = "-----BEGIN PGP ";

// The reason why core/openpgp would refuse the armored text, as far as the mock can tell without
// parsing it: exactly one armored block, of a private key.
function armorProblem(text: string): string | undefined {
  const blocks = text.split(armorBegin).length - 1;
  if (blocks === 0) return "malformed key: the text holds no armored OpenPGP block";
  if (blocks > 1) return `not exactly one key: the text holds ${String(blocks)} armored blocks`;
  const type = /-----BEGIN (PGP [A-Z ]+)-----/.exec(text)?.[1];
  if (type === undefined) return "malformed key: the armor doesn't decode";
  if (type === "PGP PUBLIC KEY BLOCK") {
    return "no secret signing key: the text holds a public key; a private key is needed";
  }
  if (type !== "PGP PRIVATE KEY BLOCK") {
    return `malformed key: the text holds a "${type}" block, not a private key`;
  }
  return undefined;
}

// The algorithm of an imported key, which the mock derives from the length of its armored text, as
// real keys' lengths go: an Ed25519 key's text is short, an RSA-2048 key's about half as long as an
// RSA-4096 key's.
function algorithmOf(text: string): string {
  if (text.length < 1500) return "ed25519";
  return text.length < 5000 ? "rsa2048" : "rsa4096";
}

// The key without its private key, as the API answers it.
function responseOf(key: SigningKeyRecord): SigningKeyResponse {
  const response: Partial<SigningKeyRecord> = { ...key, userIds: [...key.userIds] };
  delete response.privateKey;
  return response as SigningKeyResponse;
}

// An in-memory store of signing keys that answers as the API's signing keys do, for the mock API of
// `task ui:dev:mock`. Every persona may read every field, so no field is ever absent.
//
// The mock can't make or parse OpenPGP keys, so:
// - a generated key is RSA-4096, with a fingerprint derived from its id and placeholder armored
//   texts (signing-keys-data.ts);
// - an imported key is any text that holds one armored private key block, and any passphrase
//   decrypts it. Its fingerprint is derived from the text, so that importing the same text again
//   answers signing-key-exists, its algorithm from the text's length (algorithmOf), and it has one
//   user ID, "Imported key" with the fingerprint's last 16 digits, and no expiry. Its public key is
//   a placeholder; an export answers the text as it was imported;
// - a new expiry only changes expiresAt, under the same fingerprint, as the API's does.
export function createSigningKeysStore(options: SigningKeysStoreOptions): SigningKeysStore {
  const {
    actorId,
    isLinked = () => false,
    now = () => new Date(),
    newId = () => crypto.randomUUID(),
  } = options;
  const keys = new Map<string, SigningKeyRecord>(
    (options.keys ?? fixedSigningKeys).map((key) => [
      key.id,
      { ...key, userIds: [...key.userIds] },
    ]),
  );

  const isTaken = (name: string, except?: string) =>
    [...keys.values()].some((key) => key.name === name && key.id !== except);

  // Stores a new key with the fields of body and of material, as actorId at now, unless its name
  // or fingerprint is taken.
  const insert = (
    body: SigningKeyBody,
    material: Omit<SigningKeyRecord, "name" | "description" | keyof Stamps>,
  ): StoreResult<SigningKeyResponse> => {
    const name = String(body.name);
    if (isTaken(name)) {
      return { ok: false, problem: signingKeyNameTaken };
    }
    if ([...keys.values()].some((key) => key.fingerprint === material.fingerprint)) {
      return { ok: false, problem: signingKeyExists };
    }
    const at = formatTime(now());
    const key: SigningKeyRecord = {
      ...material,
      name,
      description: typeof body.description === "string" ? body.description : "",
      createdBy: actorId(),
      updatedBy: actorId(),
      createdAt: at,
      updatedAt: at,
    };
    keys.set(key.id, key);
    return { ok: true, value: responseOf(key) };
  };

  // Writes the fields of body to the key id, as actorId at now. A replace sets every field, a
  // patch only those its body holds; a patch that holds none changes nothing. A new expiry must be
  // in the future; the current one, even a past one, changes nothing.
  const write = (
    id: string,
    body: SigningKeyBody,
    kind: "replace" | "patch",
  ): StoreResult<SigningKeyResponse> => {
    const invalid = validate(body, kind, now());
    if (invalid !== undefined) {
      return { ok: false, problem: invalid };
    }
    const current = keys.get(id);
    if (current === undefined) {
      return { ok: false, problem: signingKeyNotFound };
    }
    const sets = (member: string) => kind === "replace" || body[member] !== undefined;
    if (!["name", "description", "expiresAt"].some(sets)) {
      return { ok: true, value: responseOf(current) };
    }
    const changed: SigningKeyRecord = { ...current };
    if (sets("name")) {
      changed.name = String(body.name);
    }
    if (sets("description")) {
      changed.description = typeof body.description === "string" ? body.description : "";
    }
    if (sets("expiresAt")) {
      const expiresAt =
        typeof body.expiresAt === "string" ? (parseTime(body.expiresAt) ?? null) : null;
      const currentExpiresAt = current.expiresAt === null ? null : new Date(current.expiresAt);
      if (expiresAt?.getTime() !== currentExpiresAt?.getTime()) {
        if (expiresAt !== null && expiresAt <= now()) {
          return { ok: false, problem: invalidExpiry };
        }
        changed.expiresAt = expiresAt === null ? null : formatTime(expiresAt);
      }
    }
    if (isTaken(changed.name, id)) {
      return { ok: false, problem: signingKeyNameTaken };
    }
    changed.updatedBy = actorId();
    changed.updatedAt = formatTime(now());
    keys.set(id, changed);
    return { ok: true, value: responseOf(changed) };
  };

  return {
    list: (page, visible = () => true, name) =>
      pageOf(
        [...keys.values()]
          .map(responseOf)
          .filter((key) => visible(key))
          .filter((key) => name === undefined || key.name === name),
        page,
      ),

    get: (id) => {
      const key = keys.get(id);
      return key === undefined
        ? { ok: false, problem: signingKeyNotFound }
        : { ok: true, value: responseOf(key) };
    },

    check: (body, kind) => validate(body, kind, now()),

    generate: (body) => {
      const invalid = validate(body, "generate", now());
      if (invalid !== undefined) {
        return { ok: false, problem: invalid };
      }
      const id = newId();
      const fingerprint = fingerprintOf(id);
      const userName = String(body.userName);
      const expiresAt = typeof body.expiresAt === "string" ? parseTime(body.expiresAt) : undefined;
      return insert(body, {
        id,
        fingerprint,
        algorithm: "rsa4096",
        userIds: [
          typeof body.userEmail === "string" ? `${userName} <${body.userEmail}>` : userName,
        ],
        expiresAt: expiresAt === undefined ? null : formatTime(expiresAt),
        origin: "generated",
        publicKey: placeholderArmor("PUBLIC", fingerprint),
        privateKey: placeholderArmor("PRIVATE", fingerprint),
      });
    },

    importKey: (body) => {
      const invalid = validate(body, "import", now());
      if (invalid !== undefined) {
        return { ok: false, problem: invalid };
      }
      const text = String(body.privateKey);
      const reason = armorProblem(text);
      if (reason !== undefined) {
        return { ok: false, problem: invalidSigningKey(reason) };
      }
      const fingerprint = fingerprintOf(text);
      return insert(body, {
        id: newId(),
        fingerprint,
        algorithm: algorithmOf(text),
        userIds: [`Imported key ${fingerprint.slice(-16)}`],
        expiresAt: null,
        origin: "imported",
        publicKey: placeholderArmor("PUBLIC", fingerprint),
        privateKey: text,
      });
    },

    replace: (id, body) => write(id, body, "replace"),

    patch: (id, body) => write(id, body, "patch"),

    remove: (id) => {
      if (!keys.has(id)) {
        return { ok: false, problem: signingKeyNotFound };
      }
      if (isLinked(id)) {
        return { ok: false, problem: signingKeyInUse };
      }
      keys.delete(id);
      return { ok: true, value: undefined };
    },

    exportKey: (id) => {
      const key = keys.get(id);
      return key === undefined
        ? { ok: false, problem: signingKeyNotFound }
        : { ok: true, value: key.privateKey };
    },

    isExpired: (id) => {
      const expiresAt = keys.get(id)?.expiresAt;
      return typeof expiresAt === "string" && new Date(expiresAt) <= now();
    },
  };
}
