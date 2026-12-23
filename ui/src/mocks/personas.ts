import { GroupResponseAllowedActionsItem } from "@/api/gen/client/model/groupResponseAllowedActionsItem.ts";
import { IdentityResponseAllowedActionsItem } from "@/api/gen/client/model/identityResponseAllowedActionsItem.ts";
import { KeyResponseAllowedActionsItem } from "@/api/gen/client/model/keyResponseAllowedActionsItem.ts";
import { PackageResponseAllowedActionsItem } from "@/api/gen/client/model/packageResponseAllowedActionsItem.ts";
import { PasswordResponseAllowedActionsItem } from "@/api/gen/client/model/passwordResponseAllowedActionsItem.ts";
import { PolicyResponseAllowedActionsItem } from "@/api/gen/client/model/policyResponseAllowedActionsItem.ts";
import { RepositoryResponseAllowedActionsItem } from "@/api/gen/client/model/repositoryResponseAllowedActionsItem.ts";
import { SessionResponseAllowedActionsItem } from "@/api/gen/client/model/sessionResponseAllowedActionsItem.ts";
import { SigningKeyResponseAllowedActionsItem } from "@/api/gen/client/model/signingKeyResponseAllowedActionsItem.ts";
import { allActions, isOwnedAction } from "@/mocks/actions.ts";
import { adminId, readerId, selfId } from "@/mocks/identities-data.ts";

// The personas of the mock API, which the sign-in's username picks, each a fixed identity:
// - admin may do everything;
// - reader may only read, download packages and pull repositories with a package client, which
//   a policy of its own permits, since repository:pull isn't in the read group;
// - self may read everything, edit only its own identity's fields, change (not reset) its own
//   password, create and delete its own API keys, and end its own sessions: the case that shows why an object's own
//   allowedActions are exact, while the permissions list only tells that an action is allowed on
//   some resource. It may not pull repositories, so it sees no setup for package clients.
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

// Whether action reads, such as identity:read, identity:read:username or group:readMembers, or is
// in the policies' read group as package:download is.
function isRead(action: string): boolean {
  return (action.split(":")[1]?.startsWith("read") ?? false) || action === "package:download";
}

// The writes that self may do to its own resources: its identity's fields, its password with the
// current one, its API keys, and ending its sessions.
function isOwnWrite(action: string): boolean {
  return (
    action.startsWith("identity:update:") ||
    action === "password:change" ||
    action.startsWith("apikey:create:") ||
    action === "apikey:delete" ||
    action === "session:delete"
  );
}

// Whether actor may do action on the resource with this id, or, for a create, on a new one. For
// the resources that an identity owns, passwords, API keys and sessions, the id is their owner's, which is
// all that the personas' policies look at. The policies of the personas, as Cedar would decide them.
export function isAllowed(actor: Actor, action: string, resourceId?: string): boolean {
  switch (actor.persona) {
    case "admin":
      return true;
    case "reader":
      return isRead(action) || action === "repository:pull";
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
// everything, the others only read it and its distributions, and the reader pulls it too.
export function repositoryActions(
  actor: Actor,
  id: string,
): Array<RepositoryResponseAllowedActionsItem> {
  return Object.values(RepositoryResponseAllowedActionsItem).filter((action) =>
    isAllowed(actor, action, id),
  );
}

// The allowedActions of a package with this id, as actor reads it, in a repository with
// distributions and published into published: the admin may do everything, the others only read its
// dependencies and download it. As the API lists them, package:publish needs a distribution of the repository to
// publish into, and package:unpublish one that the package is in.
export function packageActions(
  actor: Actor,
  id: string,
  distributions: ReadonlyArray<string>,
  published: ReadonlyArray<string>,
): Array<PackageResponseAllowedActionsItem> {
  return Object.values(PackageResponseAllowedActionsItem).filter(
    (action) =>
      isAllowed(actor, action, id) &&
      (action !== "package:publish" || distributions.length > 0) &&
      (action !== "package:unpublish" || published.length > 0),
  );
}

// The allowedActions of the signing key with this id, as actor reads it: the admin may do
// everything, the others nothing, as they may only read.
export function signingKeyActions(
  actor: Actor,
  id: string,
): Array<SigningKeyResponseAllowedActionsItem> {
  return Object.values(SigningKeyResponseAllowedActionsItem).filter((action) =>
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

// The allowedActions of a session of the identity with this id, as actor reads it.
export function sessionActions(
  actor: Actor,
  ownerId: string,
): Array<SessionResponseAllowedActionsItem> {
  return Object.values(SessionResponseAllowedActionsItem).filter((action) =>
    isAllowed(actor, action, ownerId),
  );
}
