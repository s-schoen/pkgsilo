import { getRouteApi } from "@tanstack/react-router";

import { useRepositoryPackagesTab } from "@/features/packages/hooks/use-repository-packages-tab.tsx";
import { RepositoryPage } from "@/features/repositories/components/repository-page.tsx";

const route = getRouteApi("/_authenticated/repositories/$id");

// A repository's page with the Packages tab, which the packages feature provides: the repositories
// feature takes the tab as an extra tab, so it never imports this feature. The route renders this
// page.
export function RepositoryPageWithPackages() {
  const { id } = route.useParams();
  const packagesTab = useRepositoryPackagesTab(id);
  return <RepositoryPage extraTabs={[packagesTab]} />;
}
