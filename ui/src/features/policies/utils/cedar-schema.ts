// The Cedar schema that the server validates policies against, in Cedar's JSON format. The binary embeds
// the UI, so the schema that the UI is built with is always the server's. The path is relative, since the
// file is outside of src/, which the @/ alias stands for.
import schemaFile from "../../../../../app/testdata/schema.json";

// The parts of the JSON format that pkgsilo's schema uses.
type RecordJson = {
  attributes: Record<string, { name: string }>;
};

type NamespaceJson = {
  entityTypes: Record<string, { memberOfTypes?: Array<string>; shape?: RecordJson }>;
  actions: Record<
    string,
    {
      memberOf?: Array<{ id: string }>;
      // An action group that is no action itself has none.
      appliesTo?: {
        principalTypes: Array<string>;
        resourceTypes: Array<string>;
        context: RecordJson;
      };
    }
  >;
};

// The members of a record by name, each with its type: "String" or the name of an entity type.
export type CedarMembers = ReadonlyMap<string, string>;

export type CedarEntityType = {
  name: string;
  // The types whose entities can hold one of this type: `package in repository`.
  parents: ReadonlyArray<string>;
  attributes: CedarMembers;
};

export type CedarAction = {
  id: string;
  principalTypes: ReadonlyArray<string>;
  resourceTypes: ReadonlyArray<string>;
  context: CedarMembers;
  // The ids of the groups that the action is in, those that hold another of its groups included.
  groups: ReadonlyArray<string>;
};

export type CedarActionGroup = {
  id: string;
  // The ids of all actions in the group, those in a group inside it included.
  actions: ReadonlyArray<string>;
};

// pkgsilo's schema has no namespaces: everything is in the one without a name.
const { entityTypes, actions }: NamespaceJson = schemaFile[""];

// The entity types by name.
export const cedarEntityTypes: ReadonlyMap<string, CedarEntityType> = new Map(
  Object.entries(entityTypes).map(([name, { memberOfTypes = [], shape }]) => [
    name,
    { name, parents: memberOfTypes, attributes: members(shape) },
  ]),
);

// The actions that a request can have by id, without those that are only groups.
export const cedarActions: ReadonlyMap<string, CedarAction> = new Map(
  Object.entries(actions).flatMap(([id, { appliesTo }]): Array<[string, CedarAction]> => {
    if (appliesTo === undefined) {
      return [];
    }
    const { principalTypes, resourceTypes, context } = appliesTo;
    const groups = [...groupsOf(id)];
    return [[id, { id, principalTypes, resourceTypes, context: members(context), groups }]];
  }),
);

// The action groups by id.
export const cedarActionGroups: ReadonlyMap<string, CedarActionGroup> = actionGroups();

function members(record: RecordJson | undefined): CedarMembers {
  return new Map(Object.entries(record?.attributes ?? {}).map(([name, type]) => [name, type.name]));
}

function groupsOf(id: string): Set<string> {
  const parents = actions[id]?.memberOf ?? [];
  return new Set(parents.flatMap((parent) => [parent.id, ...groupsOf(parent.id)]));
}

function actionGroups(): Map<string, CedarActionGroup> {
  const groups = new Map<string, Array<string>>();
  // A group without any action is one too.
  for (const [id, { appliesTo }] of Object.entries(actions)) {
    if (appliesTo === undefined) {
      groups.set(id, []);
    }
  }
  for (const action of cedarActions.values()) {
    for (const group of action.groups) {
      groups.set(group, [...(groups.get(group) ?? []), action.id]);
    }
  }
  return new Map([...groups].map(([id, ids]) => [id, { id, actions: ids }]));
}
