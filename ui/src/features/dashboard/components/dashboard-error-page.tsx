import { useDbClient } from "@tanstack/react-db";
import { useRouter } from "@tanstack/react-router";
import { useState } from "react";

import { PageHeader } from "@/components/layouts/page-header.tsx";
import { DashboardError } from "@/features/dashboard/components/dashboard-error.tsx";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import { loadCollection } from "@/lib/load-collection.ts";
import { m } from "@/paraglide/messages.js";

// The start page when its route fails, as when the repositories don't load. A retry loads the
// repositories first, so that the error stays until they're there, and then the route.
export function DashboardErrorPage() {
  const router = useRouter();
  const dbClient = useDbClient();
  const [isRetrying, setIsRetrying] = useState(false);

  async function retry() {
    setIsRetrying(true);
    try {
      await loadCollection(dbClient.collection(repositoriesCollection));
      await router.invalidate();
    } catch {
      // The error still shows, with its button.
    } finally {
      setIsRetrying(false);
    }
  }

  return (
    <>
      <PageHeader title={m.dashboard()} />
      <DashboardError
        isRetrying={isRetrying}
        onRetry={() => {
          void retry();
        }}
      />
    </>
  );
}
