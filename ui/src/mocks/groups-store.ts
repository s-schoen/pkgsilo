import { fixedGroups, fixedMemberships } from "@/mocks/groups-data.ts";
import { fieldRules } from "@/mocks/identities-store.ts";
import { badRequest, invalidBody, memberPointer } from "@/mocks/problems.ts";
import { pageOf } from "@/mocks/requests.ts";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { MemberResponse } from "@/api/gen/client/model/memberResponse.ts";
import type { Pagination } from "@/api/gen/client/model/pagination.ts";
import type { Problem } from "@/api/gen/client/model/problem.ts";
import type { MembershipRecord } from "@/mocks/groups-data.ts";
import type { StoreResult } from "@/mocks/problems.ts";
import type { PageRequest } from "@/mocks/requests.ts";

export type GroupPage = { data: Array<GroupResponse>; pagination: Pagination };
export type MemberPage = { data: Array<MemberResponse>; pagination: Pagination };

// The fields of a create or replace request, and of a merge patch, as the request's JSON holds
// them: the store checks them, as the API does, so they may be of any type.
type GroupBody = Record<string, unknown>;

export type GroupFilter = {
  name?: string;
  member?: string;
  visible?: (group: GroupResponse) => boolean;
};

// The groups and their members, as the API stores them, in the order of creation and of adding.
// Who may do what, the handlers check (groups-handlers.ts).
export type GroupsStore = {
  // A page of the groups, oldest first: with name, only the group with exactly that name; with
  // member, only the groups that the identity with this id is a member of; with visible, only
  // those that it keeps, before the page is cut.
  list: (page: PageRequest, filter?: GroupFilter) => GroupPage;
  get: (id: string) => StoreResult<GroupResponse>;
  // The problem of an invalid body of a create or replace (partial false) or of a merge patch
  // (partial true), which the write would answer, if any: the API checks the body first, before
  // the group and what the actor may set.
  check: (body: GroupBody, partial: boolean) => Problem | undefined;
  create: (body: GroupBody) => StoreResult<GroupResponse>;
  replace: (id: string, body: GroupBody) => StoreResult<GroupResponse>;
  patch: (id: string, body: GroupBody) => StoreResult<GroupResponse>;
  // Deletes the group with this id and its memberships; the identities stay.
  remove: (id: string) => StoreResult<undefined>;
  // A page of the group's members, in the order they were added.
  listMembers: (groupId: string, page: PageRequest) => StoreResult<MemberPage>;
  // Adds the identity with identityId to the group, unless it's a member already. Whether the
  // identity exists, the handlers check.
  addMember: (groupId: string, identityId: string) => StoreResult<undefined>;
  removeMember: (groupId: string, identityId: string) => StoreResult<undefined>;
  // Drops the memberships of the identity with this id, which was deleted.
  removeIdentity: (identityId: string) => void;
};

export type GroupsStoreOptions = {
  // The groups and memberships that the store starts with: fixedGroups and fixedMemberships by
  // default.
  groups?: ReadonlyArray<GroupResponse>;
  memberships?: ReadonlyArray<MembershipRecord>;
  // The identity whose changes the store records in createdBy and updatedBy: the signed-in one,
  // which a sign-in changes.
  actorId: () => string;
  // The time of a change: the clock by default.
  now?: () => Date;
  // The id of a new group: a random UUID by default.
  newId?: () => string;
};

// The problems of the API's groups (feature/group/api/errors.go), with their details.
export const groupNotFound: Problem = {
  type: "https://pkgsilo/problems/group-not-found",
  title: "Group not found",
  status: 404,
  detail: "The group does not exist.",
};

const groupNameTaken: Problem = {
  type: "https://pkgsilo/problems/group-name-taken",
  title: "Group name taken",
  status: 409,
  detail: "The group name is already taken.",
};

export const memberNotFound: Problem = {
  type: "https://pkgsilo/problems/member-not-found",
  title: "Member not found",
  status: 404,
  detail: "The identity is not a member of the group.",
};

// The problem of body's name, if any. A name of the wrong type is a 400, as the API can't decode
// it; a merge patch's null would remove the name, which a group can't lack. The rules of a name
// (NameRules, feature/group/service) are those of an identity's display name.
function validate(body: GroupBody, partial: boolean): Problem | undefined {
  const { name } = body;
  if (name !== undefined && name !== null && typeof name !== "string") {
    return badRequest;
  }
  if (partial && name === undefined) {
    return undefined;
  }
  const detail = fieldRules.displayName(typeof name === "string" ? name : "");
  return detail === undefined
    ? undefined
    : invalidBody([{ pointer: memberPointer("name"), detail }]);
}

// An in-memory store of groups and their members that answers as the API's groups do, for the
// mock API of `task ui:dev:mock`. Every persona may read every field, so no field is ever absent.
export function createGroupsStore(options: GroupsStoreOptions): GroupsStore {
  const { actorId, now = () => new Date(), newId = () => crypto.randomUUID() } = options;
  const groups = new Map<string, GroupResponse>(
    (options.groups ?? fixedGroups).map((group) => [group.id, { ...group }]),
  );
  let memberships: Array<MembershipRecord> = (options.memberships ?? fixedMemberships).map(
    (membership) => ({ ...membership }),
  );

  // Names are unique, case-sensitive.
  const isTaken = (name: string, exceptId?: string) =>
    [...groups.values()].some((group) => group.name === name && group.id !== exceptId);

  const isMember = (groupId: string, identityId: string) =>
    memberships.some(
      (membership) => membership.groupId === groupId && membership.identityId === identityId,
    );

  // Applies body's checked name, if any, to the group id, as actorId at now. A patch without a
  // name changes nothing, as the API's doesn't.
  const write = (id: string, body: GroupBody): StoreResult<GroupResponse> => {
    const current = groups.get(id);
    if (current === undefined) {
      return { ok: false, problem: groupNotFound };
    }
    if (typeof body.name !== "string") {
      return { ok: true, value: { ...current } };
    }
    if (isTaken(body.name, id)) {
      return { ok: false, problem: groupNameTaken };
    }
    const changed: GroupResponse = {
      ...current,
      name: body.name,
      updatedBy: actorId(),
      updatedAt: now().toISOString(),
    };
    groups.set(id, changed);
    return { ok: true, value: { ...changed } };
  };

  // The write of body to the group id, or the problem of an invalid body.
  const checkedWrite = (id: string, body: GroupBody, partial: boolean) => {
    const problem = validate(body, partial);
    return problem === undefined ? write(id, body) : { ok: false as const, problem };
  };

  return {
    list: (page, { name, member, visible = () => true } = {}) => {
      const all = [...groups.values()].filter(
        (group) =>
          (name === undefined || group.name === name) &&
          (member === undefined || isMember(group.id, member)) &&
          visible(group),
      );
      return pageOf(
        all.map((group) => ({ ...group })),
        page,
      );
    },

    get: (id) => {
      const group = groups.get(id);
      return group === undefined
        ? { ok: false, problem: groupNotFound }
        : { ok: true, value: { ...group } };
    },

    check: validate,

    create: (body) => {
      const problem = validate(body, false);
      if (problem !== undefined) {
        return { ok: false, problem };
      }
      const name = String(body.name);
      if (isTaken(name)) {
        return { ok: false, problem: groupNameTaken };
      }
      const at = now().toISOString();
      const group: GroupResponse = {
        id: newId(),
        name,
        createdBy: actorId(),
        updatedBy: actorId(),
        createdAt: at,
        updatedAt: at,
      };
      groups.set(group.id, group);
      return { ok: true, value: { ...group } };
    },

    replace: (id, body) => checkedWrite(id, body, false),

    patch: (id, body) => checkedWrite(id, body, true),

    remove: (id) => {
      if (!groups.delete(id)) {
        return { ok: false, problem: groupNotFound };
      }
      memberships = memberships.filter((membership) => membership.groupId !== id);
      return { ok: true, value: undefined };
    },

    listMembers: (groupId, page) => {
      if (!groups.has(groupId)) {
        return { ok: false, problem: groupNotFound };
      }
      const members = memberships
        .filter((membership) => membership.groupId === groupId)
        .map(({ identityId, createdBy, createdAt }) => ({ identityId, createdBy, createdAt }));
      return { ok: true, value: pageOf(members, page) };
    },

    addMember: (groupId, identityId) => {
      if (!groups.has(groupId)) {
        return { ok: false, problem: groupNotFound };
      }
      if (!isMember(groupId, identityId)) {
        memberships.push({
          groupId,
          identityId,
          createdBy: actorId(),
          createdAt: now().toISOString(),
        });
      }
      return { ok: true, value: undefined };
    },

    removeMember: (groupId, identityId) => {
      if (!groups.has(groupId)) {
        return { ok: false, problem: groupNotFound };
      }
      if (!isMember(groupId, identityId)) {
        return { ok: false, problem: memberNotFound };
      }
      memberships = memberships.filter(
        (membership) => membership.groupId !== groupId || membership.identityId !== identityId,
      );
      return { ok: true, value: undefined };
    },

    removeIdentity: (identityId) => {
      memberships = memberships.filter((membership) => membership.identityId !== identityId);
    },
  };
}
