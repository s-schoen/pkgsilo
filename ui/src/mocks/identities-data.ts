import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";

// The identity that the mock API is signed in as from the start: the administrator, whom pkgsilo
// created. It's the admin persona's (personas.ts).
export const adminId = "00000000-0000-4000-8000-000000000002";

// The identities of the other personas, which a sign-in with their username picks: reader, who may
// only read, and self, who may also edit its own identity.
export const readerId = "00000000-0000-4000-8000-000000000003";
export const selfId = "00000000-0000-4000-8000-000000000004";

// The nil UUID, as createdBy and updatedBy: pkgsilo itself made the change.
export const pkgsiloId = "00000000-0000-0000-0000-000000000000";

// The ids of the fixed identities other than the admin, by a short name, so that their
// createdBy and updatedBy can name each other.
const ids = {
  grace: "00000000-0000-4000-8000-000000000101",
  ada: "00000000-0000-4000-8000-000000000102",
  linus: "00000000-0000-4000-8000-000000000103",
  margaret: "00000000-0000-4000-8000-000000000104",
  ken: "00000000-0000-4000-8000-000000000105",
  barbara: "00000000-0000-4000-8000-000000000106",
  dennis: "00000000-0000-4000-8000-000000000107",
  frances: "00000000-0000-4000-8000-000000000108",
  edsger: "00000000-0000-4000-8000-000000000109",
  radia: "00000000-0000-4000-8000-000000000110",
  donald: "00000000-0000-4000-8000-000000000111",
  hedy: "00000000-0000-4000-8000-000000000112",
  alan: "00000000-0000-4000-8000-000000000113",
  annie: "00000000-0000-4000-8000-000000000114",
  tim: "00000000-0000-4000-8000-000000000115",
  joan: "00000000-0000-4000-8000-000000000116",
  ciBot: "00000000-0000-4000-8000-000000000117",
  mirrorBot: "00000000-0000-4000-8000-000000000118",
  john: "00000000-0000-4000-8000-000000000119",
};

// The identities that the mock API starts with, on every page load: the admin, the other personas,
// people that the admin or Grace created, and two machine accounts that pkgsilo created. Some were changed since,
// by themselves or someone else. They're in the order the API lists them: by creation.
export const fixedIdentities: ReadonlyArray<IdentityResponse> = [
  {
    id: adminId,
    username: "admin",
    displayName: "Administrator",
    createdBy: pkgsiloId,
    updatedBy: pkgsiloId,
    createdAt: "2026-01-05T09:00:00Z",
    updatedAt: "2026-01-05T09:00:00Z",
  },
  {
    id: readerId,
    username: "reader",
    displayName: "Read-only Reader",
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-01-05T09:05:00Z",
    updatedAt: "2026-01-05T09:05:00Z",
  },
  {
    id: selfId,
    username: "self",
    displayName: "Self-Service User",
    createdBy: adminId,
    updatedBy: selfId,
    createdAt: "2026-01-05T09:06:00Z",
    updatedAt: "2026-02-10T08:30:00Z",
  },
  {
    id: ids.grace,
    username: "grace.hopper",
    displayName: "Grace Hopper",
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-01-05T09:12:00Z",
    updatedAt: "2026-01-05T09:12:00Z",
  },
  {
    id: ids.ada,
    username: "ada.lovelace",
    displayName: "Ada Lovelace",
    createdBy: adminId,
    updatedBy: ids.ada,
    createdAt: "2026-01-06T10:30:00Z",
    updatedAt: "2026-03-14T15:09:00Z",
  },
  {
    id: ids.ciBot,
    username: "ci-bot",
    displayName: "CI",
    createdBy: pkgsiloId,
    updatedBy: pkgsiloId,
    createdAt: "2026-01-07T08:00:00Z",
    updatedAt: "2026-01-07T08:00:00Z",
  },
  {
    id: ids.mirrorBot,
    username: "mirror-bot",
    displayName: "Mirror",
    createdBy: pkgsiloId,
    updatedBy: adminId,
    createdAt: "2026-01-07T08:00:01Z",
    updatedAt: "2026-02-02T11:45:00Z",
  },
  {
    id: ids.linus,
    username: "linus",
    displayName: "Linus Torvalds",
    createdBy: ids.grace,
    updatedBy: ids.grace,
    createdAt: "2026-02-10T13:20:00Z",
    updatedAt: "2026-02-10T13:20:00Z",
  },
  {
    id: ids.margaret,
    username: "margaret.hamilton",
    displayName: "Margaret Hamilton",
    createdBy: adminId,
    updatedBy: ids.margaret,
    createdAt: "2026-02-18T07:55:00Z",
    updatedAt: "2026-07-20T20:17:00Z",
  },
  {
    id: ids.ken,
    username: "ken",
    displayName: "Ken Thompson",
    createdBy: ids.grace,
    updatedBy: ids.grace,
    createdAt: "2026-03-02T16:40:00Z",
    updatedAt: "2026-03-02T16:40:00Z",
  },
  {
    id: ids.dennis,
    username: "dmr",
    displayName: "Dennis Ritchie",
    createdBy: ids.grace,
    updatedBy: adminId,
    createdAt: "2026-03-02T16:42:00Z",
    updatedAt: "2026-09-09T09:09:00Z",
  },
  {
    id: ids.barbara,
    username: "barbara.liskov",
    displayName: "Barbara Liskov",
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-04-11T12:00:00Z",
    updatedAt: "2026-04-11T12:00:00Z",
  },
  {
    id: ids.frances,
    username: "frances.allen",
    displayName: "Frances Allen",
    createdBy: adminId,
    updatedBy: ids.frances,
    createdAt: "2026-04-28T14:05:00Z",
    updatedAt: "2026-05-01T08:30:00Z",
  },
  {
    id: ids.edsger,
    username: "ewd",
    displayName: "Edsger W. Dijkstra",
    createdBy: ids.ada,
    updatedBy: ids.ada,
    createdAt: "2026-05-19T10:10:00Z",
    updatedAt: "2026-05-19T10:10:00Z",
  },
  {
    id: ids.radia,
    username: "radia.perlman",
    displayName: "Radia Perlman",
    createdBy: ids.ada,
    updatedBy: ids.radia,
    createdAt: "2026-06-03T09:45:00Z",
    updatedAt: "2026-10-30T17:00:00Z",
  },
  {
    id: ids.donald,
    username: "knuth",
    displayName: "Donald Knuth",
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-06-25T11:11:00Z",
    updatedAt: "2026-06-25T11:11:00Z",
  },
  {
    id: ids.hedy,
    username: "hedy.lamarr",
    displayName: "Hedy Lamarr",
    createdBy: ids.margaret,
    updatedBy: ids.margaret,
    createdAt: "2026-07-14T18:30:00Z",
    updatedAt: "2026-07-14T18:30:00Z",
  },
  {
    id: ids.alan,
    username: "alan.turing",
    displayName: "Alan Turing",
    createdBy: adminId,
    updatedBy: ids.grace,
    createdAt: "2026-08-08T08:08:00Z",
    updatedAt: "2026-11-01T12:00:00Z",
  },
  {
    id: ids.annie,
    username: "annie.easley",
    displayName: "Annie Easley",
    createdBy: ids.margaret,
    updatedBy: ids.margaret,
    createdAt: "2026-09-15T15:15:00Z",
    updatedAt: "2026-09-15T15:15:00Z",
  },
  {
    id: ids.tim,
    username: "timbl",
    displayName: "Tim Berners-Lee",
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-10-12T10:00:00Z",
    updatedAt: "2026-10-12T10:00:00Z",
  },
  {
    id: ids.joan,
    username: "joan.clarke",
    displayName: "Joan Clarke",
    createdBy: ids.alan,
    updatedBy: ids.joan,
    createdAt: "2026-11-03T13:37:00Z",
    updatedAt: "2026-11-20T09:00:00Z",
  },
  {
    id: ids.john,
    username: "jmccarthy",
    displayName: "John McCarthy",
    createdBy: adminId,
    updatedBy: adminId,
    createdAt: "2026-11-18T16:00:00Z",
    updatedAt: "2026-11-18T16:00:00Z",
  },
];

// The id of the fixed identity with this username, so that other fixed data can name it.
export function idOf(username: string): string {
  const identity = fixedIdentities.find((candidate) => candidate.username === username);
  if (identity === undefined) {
    throw new Error(`no fixed identity has the username ${username}`);
  }
  return identity.id;
}
