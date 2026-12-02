import { adminId, fixedIdentities, pkgsiloId } from "@/mocks/identities-data.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";

// The id of the fixed identity with this username.
function idOf(username: string): string {
  const identity = fixedIdentities.find((candidate) => candidate.username === username);
  if (identity === undefined) {
    throw new Error(`no fixed identity has the username ${username}`);
  }
  return identity.id;
}

// A membership as the mock API stores it: its member's response, and its group.
export type MembershipRecord = {
  groupId: string;
  identityId: string;
  createdBy: string;
  createdAt: string;
};

// The ids of the fixed groups, by a short name, so that their memberships and the fixed policies
// can name them.
export const fixedGroupIds = {
  administrators: "00000000-0000-4000-8000-000000000201",
  maintainers: "00000000-0000-4000-8000-000000000202",
  ci: "00000000-0000-4000-8000-000000000203",
  releaseManagers: "00000000-0000-4000-8000-000000000204",
  security: "00000000-0000-4000-8000-000000000205",
  documentation: "00000000-0000-4000-8000-000000000206",
  auditors: "00000000-0000-4000-8000-000000000207",
  legacyMirrors: "00000000-0000-4000-8000-000000000208",
};

// The groups that the mock API starts with, on every page load: two that pkgsilo created, the
// others by the admin or by people among the fixed identities, some renamed since. They're in the
// order the API lists them: by creation.
export const fixedGroups: ReadonlyArray<GroupResponse> = [
  {
    id: fixedGroupIds.administrators,
    name: "administrators",
    createdBy: pkgsiloId,
    updatedBy: pkgsiloId,
    createdAt: "2026-01-05T09:00:30Z",
    updatedAt: "2026-01-05T09:00:30Z",
  },
  {
    id: fixedGroupIds.maintainers,
    name: "maintainers",
    createdBy: adminId,
    updatedBy: idOf("grace.hopper"),
    createdAt: "2026-01-06T11:00:00Z",
    updatedAt: "2026-03-03T09:00:00Z",
  },
  {
    id: fixedGroupIds.ci,
    name: "ci",
    createdBy: pkgsiloId,
    updatedBy: adminId,
    createdAt: "2026-01-07T08:00:02Z",
    updatedAt: "2026-02-02T11:50:00Z",
  },
  {
    id: fixedGroupIds.releaseManagers,
    name: "release-managers",
    createdBy: idOf("grace.hopper"),
    updatedBy: idOf("grace.hopper"),
    createdAt: "2026-02-20T10:00:00Z",
    updatedAt: "2026-02-20T10:00:00Z",
  },
  {
    id: fixedGroupIds.security,
    name: "Security Team",
    createdBy: adminId,
    updatedBy: idOf("barbara.liskov"),
    createdAt: "2026-04-12T09:00:00Z",
    updatedAt: "2026-06-04T10:00:00Z",
  },
  {
    id: fixedGroupIds.documentation,
    name: "documentation",
    createdBy: idOf("ada.lovelace"),
    updatedBy: idOf("ada.lovelace"),
    createdAt: "2026-05-20T14:00:00Z",
    updatedAt: "2026-05-20T14:00:00Z",
  },
  {
    id: fixedGroupIds.auditors,
    name: "auditors",
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-08-10T09:30:00Z",
    updatedAt: "2026-08-10T09:30:00Z",
  },
  {
    id: fixedGroupIds.legacyMirrors,
    name: "legacy-mirrors",
    createdBy: idOf("margaret.hamilton"),
    updatedBy: adminId,
    createdAt: "2026-09-16T10:00:00Z",
    updatedAt: "2026-11-25T16:00:00Z",
  },
];

// A fixed membership: its member's username, who added it (a username, or pkgsilo) and when.
type FixedMember = [username: string, addedBy: string, addedAt: string];

const fixedMembers: Record<string, ReadonlyArray<FixedMember>> = {
  [fixedGroupIds.administrators]: [
    ["admin", "pkgsilo", "2026-01-05T09:00:30Z"],
    ["grace.hopper", "admin", "2026-01-05T09:15:00Z"],
  ],
  [fixedGroupIds.maintainers]: [
    ["admin", "admin", "2026-01-06T11:00:30Z"],
    ["grace.hopper", "admin", "2026-01-06T11:01:00Z"],
    ["ada.lovelace", "admin", "2026-01-06T11:02:00Z"],
    ["linus", "grace.hopper", "2026-02-10T13:30:00Z"],
    ["ken", "grace.hopper", "2026-03-02T17:00:00Z"],
    ["dmr", "grace.hopper", "2026-03-02T17:01:00Z"],
  ],
  [fixedGroupIds.ci]: [
    ["ci-bot", "pkgsilo", "2026-01-07T08:00:02Z"],
    ["mirror-bot", "pkgsilo", "2026-01-07T08:00:03Z"],
  ],
  [fixedGroupIds.releaseManagers]: [
    ["ada.lovelace", "grace.hopper", "2026-02-20T10:01:00Z"],
    ["margaret.hamilton", "grace.hopper", "2026-02-20T10:02:00Z"],
    ["admin", "ada.lovelace", "2026-06-01T08:00:00Z"],
  ],
  [fixedGroupIds.security]: [
    ["barbara.liskov", "admin", "2026-04-12T09:01:00Z"],
    ["self", "admin", "2026-04-12T09:02:00Z"],
    ["radia.perlman", "barbara.liskov", "2026-06-03T10:00:00Z"],
  ],
  [fixedGroupIds.documentation]: [
    ["ewd", "ada.lovelace", "2026-05-20T14:01:00Z"],
    ["frances.allen", "ada.lovelace", "2026-05-20T14:02:00Z"],
    ["knuth", "ada.lovelace", "2026-06-26T09:00:00Z"],
    ["hedy.lamarr", "margaret.hamilton", "2026-07-15T08:00:00Z"],
    ["reader", "admin", "2026-08-01T12:00:00Z"],
  ],
  [fixedGroupIds.auditors]: [
    ["reader", "admin", "2026-08-10T09:31:00Z"],
    ["alan.turing", "admin", "2026-08-10T09:32:00Z"],
    ["joan.clarke", "alan.turing", "2026-11-03T14:00:00Z"],
  ],
  // legacy-mirrors has no members.
};

// The memberships that the mock API starts with, each group's in the order they were added: the
// admin is in a few groups, reader and self in some, and legacy-mirrors is empty.
export const fixedMemberships: ReadonlyArray<MembershipRecord> = Object.entries(
  fixedMembers,
).flatMap(([groupId, members]) =>
  members.map(([username, addedBy, createdAt]) => ({
    groupId,
    identityId: idOf(username),
    createdBy: addedBy === "pkgsilo" ? pkgsiloId : idOf(addedBy),
    createdAt,
  })),
);
