import { cedarActionGroups, cedarActions } from "@/features/policies/utils/cedar-schema.ts";
import { m } from "@/paraglide/messages.js";

// A piece of a description. The name of a field is code.
export type CedarDescriptionPart = { text: string; isCode: boolean };

type TypeInputs = { type: string; typeGenitive: string };

type FieldInputs = TypeInputs & { field: string };

type FieldMessage = {
  parts: (inputs: FieldInputs) => ReadonlyArray<{ type: string; name?: string; value?: string }>;
};

// The entity types by the prefix of their actions, with their article: as the object of a verb, which
// starts the sentence in German, and in the genitive.
const typeNames = new Map([
  ["apikey", { type: m.cedarTypeApiKey, typeGenitive: m.cedarTypeApiKeyGenitive }],
  ["group", { type: m.cedarTypeGroup, typeGenitive: m.cedarTypeGroupGenitive }],
  ["identity", { type: m.cedarTypeIdentity, typeGenitive: m.cedarTypeIdentityGenitive }],
  ["package", { type: m.cedarTypePackage, typeGenitive: m.cedarTypePackageGenitive }],
  ["password", { type: m.cedarTypePassword, typeGenitive: m.cedarTypePasswordGenitive }],
  ["policy", { type: m.cedarTypePolicy, typeGenitive: m.cedarTypePolicyGenitive }],
  ["repository", { type: m.cedarTypeRepository, typeGenitive: m.cedarTypeRepositoryGenitive }],
  ["session", { type: m.cedarTypeSession, typeGenitive: m.cedarTypeSessionGenitive }],
  ["signingkey", { type: m.cedarTypeSigningKey, typeGenitive: m.cedarTypeSigningKeyGenitive }],
]);

// The actions and groups with a text of their own, which goes before the patterns below.
const ownDescriptions = new Map<string, () => string>([
  ["read", m.cedarActionReadAll],
  ["group:readMembers", m.cedarActionGroupReadMembers],
  ["group:addMember", m.cedarActionGroupAddMember],
  ["group:removeMember", m.cedarActionGroupRemoveMember],
  ["package:create", m.cedarActionPackageCreate],
  ["package:readDependencies", m.cedarActionPackageReadDependencies],
  ["package:download", m.cedarActionPackageDownload],
  ["package:publish", m.cedarActionPackagePublish],
  ["package:unpublish", m.cedarActionPackageUnpublish],
  ["password:change", m.cedarActionPasswordChange],
  ["password:reset", m.cedarActionPasswordReset],
  ["policy:readSchema", m.cedarActionPolicyReadSchema],
  ["repository:readDistributions", m.cedarActionRepositoryReadDistributions],
  ["repository:createDistribution", m.cedarActionRepositoryCreateDistribution],
  ["repository:updateDistribution", m.cedarActionRepositoryUpdateDistribution],
  ["repository:deleteDistribution", m.cedarActionRepositoryDeleteDistribution],
  ["repository:pull", m.cedarActionRepositoryPull],
  ["signingkey:export", m.cedarActionSigningKeyExport],
  ["signingkey:use", m.cedarActionSigningKeyUse],
]);

// The patterns of `<type>:<verb>`, which every type can have.
const typeDescriptions = new Map<string, (inputs: TypeInputs) => string>([
  ["read", m.cedarActionRead],
  ["delete", m.cedarActionDelete],
  ["readFields", m.cedarActionReadFields],
  ["create", m.cedarActionCreate],
  ["update", m.cedarActionUpdate],
]);

// The patterns of `<type>:<verb>:<field>`.
const fieldDescriptions = new Map<string, FieldMessage>([
  ["read", m.cedarActionReadField],
  ["create", m.cedarActionCreateField],
  ["update", m.cedarActionUpdateField],
]);

// Describes in a sentence what an action or an action group of the schema allows. It's undefined for any
// other id; the unit test fails for an action of the schema that has no description.
export function describeCedarAction(id: string): ReadonlyArray<CedarDescriptionPart> | undefined {
  if (!cedarActions.has(id) && !cedarActionGroups.has(id)) {
    return undefined;
  }
  const own = ownDescriptions.get(id);
  if (own !== undefined) {
    return [{ text: own(), isCode: false }];
  }
  const segments = id.split(":");
  const [prefix = "", verb = ""] = segments;
  const field = segments.at(2);
  const names = typeNames.get(prefix);
  if (names === undefined) {
    return undefined;
  }
  const inputs = { type: names.type(), typeGenitive: names.typeGenitive() };
  if (field !== undefined) {
    const message = fieldDescriptions.get(verb);
    return message && descriptionParts(message, { ...inputs, field });
  }
  const text = typeDescriptions.get(verb)?.(inputs);
  return text === undefined ? undefined : [{ text, isCode: false }];
}

// The parts of a message that marks code with {#code}…{/code}, its only markup.
function descriptionParts(message: FieldMessage, inputs: FieldInputs): Array<CedarDescriptionPart> {
  const parts: Array<CedarDescriptionPart> = [];
  let isCode = false;
  for (const { type, value } of message.parts(inputs)) {
    if (type !== "text") {
      isCode = type === "markup-start";
    } else if (value !== undefined) {
      const last = parts.at(-1);
      if (last?.isCode === isCode) {
        last.text += value;
      } else {
        parts.push({ text: value, isCode });
      }
    }
  }
  return parts;
}
