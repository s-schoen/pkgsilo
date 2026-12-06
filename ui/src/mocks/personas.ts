import { GroupResponseAllowedActionsItem } from "@/api/gen/client/model/groupResponseAllowedActionsItem.ts";
import { IdentityResponseAllowedActionsItem } from "@/api/gen/client/model/identityResponseAllowedActionsItem.ts";
import { KeyResponseAllowedActionsItem } from "@/api/gen/client/model/keyResponseAllowedActionsItem.ts";
import { PasswordResponseAllowedActionsItem } from "@/api/gen/client/model/passwordResponseAllowedActionsItem.ts";
import { PolicyResponseAllowedActionsItem } from "@/api/gen/client/model/policyResponseAllowedActionsItem.ts";
import { RepositoryResponseAllowedActionsItem } from "@/api/gen/client/model/repositoryResponseAllowedActionsItem.ts";
import { allActions, isOwnedAction } from "@/mocks/actions.ts";
import { adminId, readerId, selfId } from "@/mocks/identities-data.ts";

// The personas of the mock API, which the sign-in's username picks, each a fixed identity:
// - admin may do everything;
// - reader may only read;
// - self may read everything, edit only its own identity's fields, change (not reset) its own
//   password, and create and delete its own API keys: the case that shows why an object's own
//   allowedActions are exact, while the permissions list only tells that an action is allowed on
//   some resource.
export type Persona = "admin" | "reader" | "self";

export const personaIds: Readonly<Record<Persona, string>> = {
  admin: adminId,
  reader: readerId,
  self: selfId,
};

// The signed-in identity and its persona.
export type Actor = { id: string; persona: Persona };

// The persona whose username is username, if any.
export function personaOf(username: string): Persona | undefined {
  return Object.keys(personaIds).find((persona) => persona === username) as Persona | undefined;
}

// Whether action reads, such as identity:read, identity:read:username or group:readMembers.
function isRead(action: string): boolean {
  return action.split(":")[1]?.startsWith("read") ?? false;
}

// The writes that self may do to its own resources: its identity's fields, its password with the
// current one, and its API keys.
function isOwnWrite(action: string): boolean {
  return (
    action.startsWith("identity:update:") ||
    action === "password:change" ||
    action.startsWith("apikey:create:") ||
    action === "apikey:delete"
  );
}

// Whether actor may do action on the resource with this id, or, for a create, on a new one. For
// the resources that an identity owns, passwords and API keys, the id is their owner's, which is
// all that the personas' policies look at. The policies of the personas, as Cedar would decide them.
export function isAllowed(actor: Actor, action: string, resourceId?: string): boolean {
  switch (actor.persona) {
    case "admin":
      return true;
    case "reader":
      return isRead(action);
    case "self":
      return isRead(action) || (isOwnWrite(action) && resourceId === actor.id);
  }
}

// Whether actor may do action on some resource of its type: the permissions list without owner.
// Each persona that may write some resource may write its own.
function isAllowedOnSome(actor: Actor, action: string): boolean {
  return isAllowed(actor, action) || isAllowed(actor, action, actor.id);
}

// The permissions list of GET /identities/me/permissions: without owner, every action that's allowed
// on some resource; with owner, the actions on the resources that the identity with that id owns.
export function permissionsOf(actor: Actor, ownerId?: string): Array<string> {
  return ownerId === undefined
    ? allActions.filter((action) => isAllowedOnSome(actor, action))
    : allActions.filter((action) => isOwnedAction(action) && isAllowed(actor, action, ownerId));
}

// The allowedActions of the identity with this id, as actor reads it.
export function identityActions(
  actor: Actor,
  id: string,
): Array<IdentityResponseAllowedActionsItem> {
  return Object.values(IdentityResponseAllowedActionsItem).filter((action) =>
    isAllowed(actor, action, id),
  );
}

// The allowedActions of the group with this id, as actor reads it: the admin may do everything,
// the others only read its members.
export function groupActions(actor: Actor, id: string): Array<GroupResponseAllowedActionsItem> {
  return Object.values(GroupResponseAllowedActionsItem).filter((action) =>
    isAllowed(actor, action, id),
  );
}

// The allowedActions of the policy with this id, as actor reads it: the admin may do everything,
// the others nothing.
export function policyActions(actor: Actor, id: string): Array<PolicyResponseAllowedActionsItem> {
  return Object.values(PolicyResponseAllowedActionsItem).filter((action) =>
    isAllowed(actor, action, id),
  );
}

// The allowedActions of the repository with this id, as actor reads it: the admin may do
// everything, the others only read its distributions.
export function repositoryActions(
  actor: Actor,
  id: string,
): Array<RepositoryResponseAllowedActionsItem> {
  return Object.values(RepositoryResponseAllowedActionsItem).filter((action) =>
    isAllowed(actor, action, id),
  );
}

// The allowedActions of the password of the identity with this id, as actor reads it.
export function passwordActions(
  actor: Actor,
  ownerId: string,
): Array<PasswordResponseAllowedActionsItem> {
  return Object.values(PasswordResponseAllowedActionsItem).filter((action) =>
    isAllowed(actor, action, ownerId),
  );
}

// The allowedActions of an API key of the identity with this id, as actor reads it.
export function apiKeyActions(actor: Actor, ownerId: string): Array<KeyResponseAllowedActionsItem> {
  return Object.values(KeyResponseAllowedActionsItem).filter((action) =>
    isAllowed(actor, action, ownerId),
  );
}
