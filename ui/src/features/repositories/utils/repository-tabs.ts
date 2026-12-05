// The tabs of a repository's page, by the ids that its URL's ?tab= names.
export const repositoryTabs = ["distributions"] as const;

export type RepositoryTab = (typeof repositoryTabs)[number];
