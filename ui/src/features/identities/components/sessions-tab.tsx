import IconDevices from "@tabler/icons-react/icons/IconDevices";
import IconLogout from "@tabler/icons-react/icons/IconLogout";
import { useLiveQuery } from "@tanstack/react-db";
import { useMemo } from "react";

import { useGetCurrentSession } from "@/api/gen/client/sessions/sessions.ts";
import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import { sessionsCollection } from "@/features/identities/api/sessions-collection.ts";
import {
  sessionColumns,
  sessionSorting,
} from "@/features/identities/components/session-columns.tsx";
import { useEndSessions } from "@/features/identities/hooks/use-end-sessions.ts";
import { useSessionPermissions } from "@/features/identities/hooks/use-session-permissions.ts";
import { loadFailureOf } from "@/lib/load-failure.ts";
import { m } from "@/paraglide/messages.js";

import type { DataTableDeleteText } from "@/components/ui/data-table";

import styles from "@/features/identities/components/sessions-tab.module.css";

// The words of the list's delete: a session ends.
const endText: DataTableDeleteText = {
  label: m.sessionEnd,
  title: (count) => m.sessionsEndTitle({ count }),
  description: m.sessionsEndDescription,
  icon: IconLogout,
};

type SessionsTabProps = {
  // The identity whose sessions the tab shows.
  identityId: string;
};

// The Sessions tab of an identity's page: the identity's active sessions, the last used first, which
// the route's loader has loaded into sessionsCollection, with the search but without filters,
// grouping or display options. The user ends sessions, one or the selected ones, after a
// confirmation, as far as each session allows (useSessionPermissions); the current one, which a
// badge marks, ends by signing out instead. The API leaves out the sessions that the user may not
// read, so the empty state doesn't claim that there are none.
export function SessionsTab({ identityId }: SessionsTabProps) {
  const live = useLiveQuery((q) => q.from({ session: sessionsCollection(identityId) }));
  const { data: sessions, isLoading } = live;
  const loadFailure = loadFailureOf(live);
  const currentId = useGetCurrentSession().data?.data.data.id;
  const { of } = useSessionPermissions();
  const endSessions = useEndSessions(identityId);
  const columns = useMemo(() => sessionColumns(currentId), [currentId]);

  return (
    <div className={styles.list}>
      <DataTable
        label={m.sessions()}
        columns={columns}
        rows={sessions}
        isLoading={isLoading}
        loadFailure={loadFailure}
        getRowId={(session) => session.id}
        initialSorting={sessionSorting}
        hasDisplayOptions={false}
        onDelete={async (selected) => {
          await endSessions(selected);
        }}
        canDelete={(session) => of(session).canEnd}
        deleteText={endText}
        emptyState={<DataTableEmptyState icon={IconDevices} message={m.sessionsEmpty()} />}
      />
    </div>
  );
}
