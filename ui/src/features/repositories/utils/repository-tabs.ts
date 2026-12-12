import type { TablerIcon } from "@tabler/icons-react";
import type { ReactNode } from "react";

// The repository page's own tabs, by the ids that its URL's ?tab= names.
export const repositoryTabs = ["distributions"] as const;

export type RepositoryTab = (typeof repositoryTabs)[number];

// A distribution page's own tabs, by the ids that its URL's ?tab= names: its current index, and
// how to use it with package clients.
export const distributionTabs = ["index", "use"] as const;

// A tab that a feature adds before the repository page's own tabs, as the packages feature adds its
// Packages tab, what a repository holds first, and likewise before a distribution page's. The route passes it in (RepositoryPage's extraTabs),
// so the repositories feature never imports the feature that provides it. The URL's ?tab= holds
// its id; it's visible where isVisible says so, and its panel renders only while it's selected.
export type ExtraRepositoryTab = {
  id: string;
  label: string;
  icon: TablerIcon;
  isVisible: boolean;
  panel: ReactNode;
};
