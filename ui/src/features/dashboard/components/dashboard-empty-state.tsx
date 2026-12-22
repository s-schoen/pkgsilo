import IconPackages from "@tabler/icons-react/icons/IconPackages";

import { Button } from "@/components/ui/button";
import { DataTableEmptyState } from "@/components/ui/data-table";
import { m } from "@/paraglide/messages.js";

type DashboardEmptyStateProps = {
  // Whether the actor may read repositories: false shows the welcome.
  canList: boolean;
  // Whether the actor may create a repository, which the button does.
  canCreate: boolean;
  // Opens the page that creates a repository.
  onCreate: () => void;
};

// What the dashboard shows instead of its sections: that there's no repository yet, with the button
// that creates one, or a welcome for an actor that may not read repositories.
export function DashboardEmptyState({ canList, canCreate, onCreate }: DashboardEmptyStateProps) {
  if (!canList) {
    return <DataTableEmptyState icon={IconPackages} message={m.welcome()} />;
  }
  return (
    <DataTableEmptyState icon={IconPackages} message={m.repositoriesEmpty()}>
      {canCreate && <Button onPress={onCreate}>{m.repositoryNew()}</Button>}
    </DataTableEmptyState>
  );
}
