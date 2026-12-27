// The distributions of the repository that a policy is for: these, or all of them, including those
// created later.
export type TemplateDistributions = Array<string> | "all";

// Whom a policy is for: one identity, or the members of a group.
export type TemplatePrincipal = {
  type: "Identity" | "Group";
  id: string;
  // The username or the group's name, which only the comment shows.
  name: string;
};

type RepositoryValues = {
  repository: { id: string; name: string };
  distributions: TemplateDistributions;
};

// A template with the values of its fields:
// - public: anyone may pull, without credentials;
// - publish: a CI account may publish with pkgsilo-publish;
// - pull: package clients may pull a private distribution.
export type PolicyTemplateValues =
  | ({ template: "public" } & RepositoryValues)
  | ({ template: "publish" | "pull"; principal: TemplatePrincipal } & RepositoryValues);

export type PolicyTemplateResult = {
  // A suggestion for the policy's name.
  name: string;
  // The policy's Cedar, without a line break at the end.
  source: string;
};

// The most characters of a policy's name, as policyNameSchema checks it.
const nameMaxLength = 128;

// Turns a template and its values into a policy. The source starts with a comment that names who and
// what, since the Cedar holds only ids; it's in English in every locale, as the source is stored.
// No value needs escaping: a comment ends at a line break, which no name can hold, and the strings
// hold only ids and the names of distributions, which are lowercase letters, digits, ".", "_" and "-".
export function fillPolicyTemplate(values: PolicyTemplateValues): PolicyTemplateResult {
  const { template, repository, distributions } = values;
  const names = distributions === "all" ? [] : distributions;
  const target = `${repository.name}: ${distributions === "all" ? "all distributions" : names.join(", ")}`;
  return {
    name: [template, repository.name, ...names].join("-").slice(0, nameMaxLength),
    source: `// ${subject(values)} ${template === "publish" ? "publish to" : "pull"} ${target}\n${statements(values)}`,
  };
}

function subject(values: PolicyTemplateValues): string {
  if (values.template === "public") {
    return "Anyone may";
  }
  const { type, name } = values.principal;
  return type === "Group" ? `members of ${name} may` : `${name} may`;
}

function statements(values: PolicyTemplateValues): string {
  const repository = `Repository::"${values.repository.id}"`;
  const when = distributionCondition(values.distributions);
  if (values.template === "public") {
    return pullStatement('principal == Anonymous::"anonymous"', repository, when);
  }
  const { type, id } = values.principal;
  const principal = `principal ${type === "Group" ? "in" : "=="} ${type}::"${id}"`;
  return values.template === "pull"
    ? pullStatement(principal, repository, when)
    : publishStatements(principal, repository, when);
}

function pullStatement(principal: string, repository: string, when: string): string {
  return `permit (
  ${principal},
  action == Action::"repository:pull",
  resource == ${repository}
)${when};`;
}

// What pkgsilo-publish needs. repository:read:name lets it find the repository by its name, and
// package:create is a statement of its own because its context has no distribution to compare.
function publishStatements(principal: string, repository: string, when: string): string {
  return `permit (
  ${principal},
  action in [
    Action::"repository:read",
    Action::"repository:read:name",
    Action::"repository:readDistributions"
  ],
  resource == ${repository}
);

permit (
  ${principal},
  action == Action::"package:create",
  resource in ${repository}
);

permit (
  ${principal},
  action == Action::"package:publish",
  resource in ${repository}
)${when};`;
}

// The when clause that limits a statement to the distributions, empty for all of them.
function distributionCondition(distributions: TemplateDistributions): string {
  if (distributions === "all") {
    return "";
  }
  const names = distributions.map((name) => `"${name}"`);
  return names.length === 1
    ? ` when { context.distribution == ${names[0]} }`
    : ` when { [${names.join(", ")}].contains(context.distribution) }`;
}
