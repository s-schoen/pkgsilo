import type { CreateGroupRequest } from "@/api/gen/client/model/createGroupRequest.ts";
import type { CreateIdentityRequest } from "@/api/gen/client/model/createIdentityRequest.ts";
import type { CreateKeyRequest } from "@/api/gen/client/model/createKeyRequest.ts";
import type { CreatePolicyRequest } from "@/api/gen/client/model/createPolicyRequest.ts";
import type { CreateRepositoryRequest } from "@/api/gen/client/model/createRepositoryRequest.ts";
import type { GroupResponseAllowedActionsItem } from "@/api/gen/client/model/groupResponseAllowedActionsItem.ts";
import type { IdentityResponseAllowedActionsItem } from "@/api/gen/client/model/identityResponseAllowedActionsItem.ts";
import type { KeyResponseAllowedActionsItem } from "@/api/gen/client/model/keyResponseAllowedActionsItem.ts";
import type { PackageResponseAllowedActionsItem } from "@/api/gen/client/model/packageResponseAllowedActionsItem.ts";
import type { PasswordResponseAllowedActionsItem } from "@/api/gen/client/model/passwordResponseAllowedActionsItem.ts";
import type { PolicyResponseAllowedActionsItem } from "@/api/gen/client/model/policyResponseAllowedActionsItem.ts";
import type { RepositoryResponseAllowedActionsItem } from "@/api/gen/client/model/repositoryResponseAllowedActionsItem.ts";
import type { SessionResponseAllowedActionsItem } from "@/api/gen/client/model/sessionResponseAllowedActionsItem.ts";
import type { SigningKeyResponseAllowedActionsItem } from "@/api/gen/client/model/signingKeyResponseAllowedActionsItem.ts";

// The resource types of the API's policies (app/testdata/schema.cedarschema).
type ResourceType =
  | "identity"
  | "group"
  | "apikey"
  | "password"
  | "session"
  | "policy"
  | "repository"
  | "package"
  | "signingkey";

// The create action of each field of a create request, such as identity:create:username: the API
// checks one per field that the request sets.
type CreateActions<Type extends ResourceType, Request> = `${Type}:create:${keyof Request & string}`;

// The actions that the UI asks the permissions list about: what the API's permissions endpoint
// lists, by name. The API types the list as plain strings, since one endpoint lists the actions of
// every type; this union holds the ones that the UI checks: every object action (each resource's
// allowedActions enum), reading each type, and the create of each field, or of the whole object for
// a package, whose fields come from its file. A signing key's creates are its fields' rather than
// the requests' members: userName and userEmail set its userIds, and an import's private key and
// passphrase are no fields at all.
export type Action =
  | IdentityResponseAllowedActionsItem
  | GroupResponseAllowedActionsItem
  | KeyResponseAllowedActionsItem
  | PasswordResponseAllowedActionsItem
  | SessionResponseAllowedActionsItem
  | PolicyResponseAllowedActionsItem
  | RepositoryResponseAllowedActionsItem
  | PackageResponseAllowedActionsItem
  | SigningKeyResponseAllowedActionsItem
  | `${ResourceType}:read`
  | CreateActions<"identity", CreateIdentityRequest>
  | CreateActions<"group", CreateGroupRequest>
  | CreateActions<"apikey", CreateKeyRequest>
  | CreateActions<"policy", CreatePolicyRequest>
  | CreateActions<"repository", CreateRepositoryRequest>
  | "package:create"
  | `signingkey:create:${"name" | "description" | "userIds" | "expiresAt"}`;
