import IconBrandDebian from "@tabler/icons-react/icons/IconBrandDebian";
import IconBrandRedhat from "@tabler/icons-react/icons/IconBrandRedhat";

import { m } from "@/paraglide/messages.js";

import type { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";
import type { TablerIcon } from "@tabler/icons-react";

// How the UI shows each format of a repository: its name, the package format's own (deb,
// rpm), a line on the clients that read it, for the format picker, and an icon of the family of
// distributions that it comes from.
export const repositoryFormatInfo: Record<
  RepositoryResponseFormat,
  { label: () => string; description: () => string; icon: TablerIcon }
> = {
  deb: {
    label: m.repositoryFormatDeb,
    description: m.repositoryFormatDebDescription,
    icon: IconBrandDebian,
  },
  rpm: {
    label: m.repositoryFormatRpm,
    description: m.repositoryFormatRpmDescription,
    icon: IconBrandRedhat,
  },
};
