// The tabs of a group's page, by the ids that its URL's ?tab= names.
export const groupTabs = ["members"] as const;

export type GroupTab = (typeof groupTabs)[number];
