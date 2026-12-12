import { getRouteApi } from "@tanstack/react-router";

import { useDistributionPackagesTab } from "@/features/packages/hooks/use-distribution-packages-tab.tsx";
import { DistributionPage } from "@/features/repositories/components/distribution-page.tsx";

const route = getRouteApi("/_authenticated/repositories/$id_/distributions/$name");

// A distribution's page with the Packages tab, which the packages feature provides: the
// repositories feature takes the tab as an extra tab, so it never imports this feature. The route
// renders this page.
export function DistributionPageWithPackages() {
  const { id, name } = route.useParams();
  const packagesTab = useDistributionPackagesTab(id, name);
  return <DistributionPage extraTabs={[packagesTab]} />;
}
