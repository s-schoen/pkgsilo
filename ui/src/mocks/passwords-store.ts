import { fixedPasswords } from "@/mocks/credentials-data.ts";

import type { PasswordRecord } from "@/mocks/credentials-data.ts";

// The passwords of identities, at most one each, as the API stores them, but with the password
// itself, for the check of a change's current password. Who may do what, the handlers check
// (passwords-handlers.ts).
export type PasswordsStore = {
  // The password of the identity with this id, if it has one.
  get: (identityId: string) => PasswordRecord | undefined;
  // Sets the password of the identity with this id, whether it has one or not, and returns it.
  set: (identityId: string, password: string) => PasswordRecord;
  // Whether password is the one of the identity with this id; false if it has none.
  matches: (identityId: string, password: string) => boolean;
  // Removes the password of the identity with this id, and reports whether it had one.
  remove: (identityId: string) => boolean;
};

export type PasswordsStoreOptions = {
  // The passwords that the store starts with, by identity: fixedPasswords by default.
  passwords?: ReadonlyMap<string, PasswordRecord>;
  // The time of a change: the clock by default.
  now?: () => Date;
};

// An in-memory store of passwords for the mock API of `task ui:dev:mock`.
export function createPasswordsStore(options: PasswordsStoreOptions = {}): PasswordsStore {
  const { now = () => new Date() } = options;
  const passwords = new Map(options.passwords ?? fixedPasswords(now()));

  return {
    get: (identityId) => {
      const record = passwords.get(identityId);
      return record === undefined ? undefined : { ...record };
    },

    set: (identityId, password) => {
      const record = { setAt: now().toISOString(), password };
      passwords.set(identityId, record);
      return { ...record };
    },

    matches: (identityId, password) => passwords.get(identityId)?.password === password,

    remove: (identityId) => passwords.delete(identityId),
  };
}
