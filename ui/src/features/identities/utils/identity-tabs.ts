import type { TablerIcon } from "@tabler/icons-react";
import type { ReactNode } from "react";

// A tab that a feature adds after the identity page's own tabs. The route passes it in
// (IdentityPage's extraTabs), so the identities feature never imports the feature that provides it.
// The URL's ?tab= holds its id; it's visible where isVisible says so, and its panel renders only
// while it's selected.
export type ExtraIdentityTab = {
  id: string;
  label: string;
  icon: TablerIcon;
  isVisible: boolean;
  panel: ReactNode;
};
