import IconAlertCircle from "@tabler/icons-react/icons/IconAlertCircle";

import { Button } from "@/components/ui/button";
import { DataTableEmptyState } from "@/components/ui/data-table";
import { m } from "@/paraglide/messages.js";

type DashboardErrorProps = {
  // Whether the dashboard is loading again.
  isRetrying: boolean;
  // Loads the dashboard again.
  onRetry: () => void;
};

// What the dashboard shows instead of its sections when it can't be loaded, with the button that
// loads it again.
export function DashboardError({ isRetrying, onRetry }: DashboardErrorProps) {
  return (
    <div role="alert">
      <DataTableEmptyState icon={IconAlertCircle} message={m.dashboardFailed()}>
        <Button variant="secondary" isPending={isRetrying} onPress={onRetry}>
          {m.tryAgain()}
        </Button>
      </DataTableEmptyState>
    </div>
  );
}
