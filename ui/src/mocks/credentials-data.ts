import { adminId, fixedIdentities, readerId, selfId } from "@/mocks/identities-data.ts";

// The id of the fixed identity with this username.
function idOf(username: string): string {
  const identity = fixedIdentities.find((candidate) => candidate.username === username);
  if (identity === undefined) {
    throw new Error(`no fixed identity has the username ${username}`);
  }
  return identity.id;
}

// The password of every fixed identity that has one, which changing it must give as the current
// one. The sign-in of the mock API takes any password.
export const fixedPassword = "password";

// The fixed identities without a password: the machine accounts, which use API keys, and the
// newest person, whom nobody gave one yet.
const withoutPassword = new Set(["ci-bot", "mirror-bot", "jmccarthy"]);

// A password as the mock API stores it: when it was set, and the password itself, which the API
// never stores, for the check of a change's current password.
export type PasswordRecord = { setAt: string; password: string };

// The passwords that the mock API starts with, by their identity's id: each was set when its
// identity was created, but the personas', which they changed a while ago.
export function fixedPasswords(now: Date): Map<string, PasswordRecord> {
  const changed = new Set([adminId, readerId, selfId]);
  return new Map(
    fixedIdentities
      .filter(({ username }) => username === undefined || !withoutPassword.has(username))
      .map(({ id, createdAt }) => [
        id,
        {
          setAt: changed.has(id) ? daysFrom(now, -12) : (createdAt ?? daysFrom(now, -100)),
          password: fixedPassword,
        },
      ]),
  );
}

// An API key as the mock API stores it: its response's fields, all of them, and its identity.
export type APIKeyRecord = {
  id: string;
  identityId: string;
  name: string;
  keySuffix: string;
  expiresAt: string | null;
  lastUsedAt: string | null;
  createdBy: string;
  createdAt: string;
};

// The time days from now, as the API writes it; a negative days lies in the past.
function daysFrom(now: Date, days: number): string {
  return new Date(now.getTime() + days * 24 * 60 * 60 * 1000).toISOString();
}

// The fields of a fixed key, its times in days from now: expires null never expires, lastUsed null
// was never used.
type FixedKey = {
  name: string;
  suffix: string;
  created: number;
  expires: number | null;
  lastUsed: number | null;
  createdBy?: string;
};

const fixedKeys: Record<string, ReadonlyArray<FixedKey>> = {
  [adminId]: [
    { name: "Laptop", suffix: "Q7ZK", created: -90, expires: 275, lastUsed: -0.1 },
    { name: "Old laptop", suffix: "M2PA", created: -400, expires: -35, lastUsed: -40 },
    { name: "Terraform", suffix: "X4RT", created: -20, expires: null, lastUsed: -2 },
    { name: "Backup script", suffix: "B6WN", created: -3, expires: 87, lastUsed: null },
  ],
  [readerId]: [{ name: "Dashboard", suffix: "R3DE", created: -60, expires: 30, lastUsed: -1 }],
  [selfId]: [
    { name: "Workstation", suffix: "S5LF", created: -45, expires: 45, lastUsed: -0.5 },
    { name: "Trial", suffix: "T2RY", created: -200, expires: -100, lastUsed: null },
    {
      name: "Given by the admin",
      suffix: "G1VN",
      created: -10,
      expires: null,
      lastUsed: null,
      createdBy: adminId,
    },
  ],
  [idOf("grace.hopper")]: [
    { name: "Compiler builds", suffix: "C0BL", created: -150, expires: 215, lastUsed: -4 },
    { name: "Notebook", suffix: "N8BK", created: -30, expires: 60, lastUsed: null },
  ],
  [idOf("ci-bot")]: [
    {
      name: "GitHub Actions",
      suffix: "GH4A",
      created: -120,
      expires: 245,
      lastUsed: -0.02,
      createdBy: adminId,
    },
    {
      name: "GitLab CI",
      suffix: "GL9C",
      created: -300,
      expires: -1,
      lastUsed: -2,
      createdBy: adminId,
    },
  ],
  [idOf("mirror-bot")]: [
    {
      name: "Mirror sync",
      suffix: "MS7Y",
      created: -250,
      expires: null,
      lastUsed: -0.01,
      createdBy: adminId,
    },
  ],
};

// The API keys that the mock API starts with, in the order the API lists them: by creation. Some
// identities have none; their times lie around now, so that the same keys stay expired or not.
export function fixedAPIKeys(now: Date): Array<APIKeyRecord> {
  let n = 0;
  return Object.entries(fixedKeys)
    .flatMap(([identityId, keys]) =>
      keys.map((key) => {
        n += 1;
        return {
          id: `00000000-0000-4000-8000-${String(n).padStart(12, "0").replace(/^0/, "a")}`,
          identityId,
          name: key.name,
          keySuffix: key.suffix,
          expiresAt: key.expires === null ? null : daysFrom(now, key.expires),
          lastUsedAt: key.lastUsed === null ? null : daysFrom(now, key.lastUsed),
          createdBy: key.createdBy ?? identityId,
          createdAt: daysFrom(now, key.created),
        };
      }),
    )
    .toSorted((a, b) => a.createdAt.localeCompare(b.createdAt) || a.id.localeCompare(b.id));
}
