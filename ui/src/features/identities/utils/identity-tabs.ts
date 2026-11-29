// The tabs of an identity's page, by the ids that its URL's ?tab= names.
export const identityTabs = ["api-keys"] as const;

export type IdentityTab = (typeof identityTabs)[number];
