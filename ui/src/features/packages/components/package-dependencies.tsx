import IconAlertTriangle from "@tabler/icons-react/icons/IconAlertTriangle";
import IconPackages from "@tabler/icons-react/icons/IconPackages";
import { useQuery } from "@tanstack/react-query";
import { useId } from "react";

import { Button } from "@/components/ui/button";
import { DataTableEmptyState } from "@/components/ui/data-table";
import { Disclosure } from "@/components/ui/disclosure";
import { Spinner } from "@/components/ui/spinner";
import { packageDependenciesQueryOptions } from "@/features/packages/api/package-dependencies-query.ts";
import { m } from "@/paraglide/messages.js";

import type { PackageDependenciesResponseDependenciesItem } from "@/api/gen/client/model/packageDependenciesResponseDependenciesItem.ts";

import styles from "@/features/packages/components/package-dependencies.module.css";

// The most dependencies of a kind that show at once: a longer list, such as what a library
// provides, starts collapsed.
const maxShown = 10;

// The name of each kind, as the format spells its field: the same in every locale, since that's what
// apt, dnf and their manuals say.
const kindLabels = {
  preDepends: m.packageDependenciesPreDepends,
  depends: m.packageDependenciesDepends,
  requires: m.packageDependenciesRequires,
  recommends: m.packageDependenciesRecommends,
  suggests: m.packageDependenciesSuggests,
  supplements: m.packageDependenciesSupplements,
  enhances: m.packageDependenciesEnhances,
  breaks: m.packageDependenciesBreaks,
  conflicts: m.packageDependenciesConflicts,
  replaces: m.packageDependenciesReplaces,
  obsoletes: m.packageDependenciesObsoletes,
  provides: m.packageDependenciesProvides,
} satisfies Record<PackageDependenciesResponseDependenciesItem["kind"], () => string>;

type PackageDependenciesProps = {
  repositoryId: string;
  packageId: string;
};

// The dependencies that a package's page lists: one list for each kind that the package states, in
// the API's order, which puts what the package provides last, and each dependency as the package's
// format writes it. They come from packageDependenciesQueryOptions, which the route's loader starts
// to load without waiting: until they're there, a spinner shows, and a failure to load them says so,
// with a button that tries again.
export function PackageDependencies({ repositoryId, packageId }: PackageDependenciesProps) {
  const {
    data: response,
    isPending,
    isFetching,
    refetch,
  } = useQuery(packageDependenciesQueryOptions(repositoryId, packageId));

  if (isPending) {
    return <Spinner />;
  }
  if (response === undefined) {
    return (
      <div role="alert">
        <DataTableEmptyState icon={IconAlertTriangle} message={m.packageDependenciesFailed()}>
          <Button variant="secondary" isPending={isFetching} onPress={() => void refetch()}>
            {m.tryAgain()}
          </Button>
        </DataTableEmptyState>
      </div>
    );
  }
  const { dependencies: groups = [] } = response.data.data;
  if (groups.length === 0) {
    return <DataTableEmptyState icon={IconPackages} message={m.packageDependenciesEmpty()} />;
  }
  return (
    <div className={styles.groups}>
      {groups.map((group) => (
        <DependencyGroup key={group.kind} group={group} />
      ))}
    </div>
  );
}

// The dependencies of one kind below its name, collapsed if there are more than maxShown.
function DependencyGroup({ group }: { group: PackageDependenciesResponseDependenciesItem }) {
  const headingId = useId();
  const { kind, items } = group;
  const list = (
    <ul className={styles.items} aria-labelledby={headingId}>
      {items.map((item) => (
        <li key={item} className={styles.item}>
          {item}
        </li>
      ))}
    </ul>
  );

  return (
    <div className={styles.group}>
      <h3 id={headingId} className={styles.kind}>
        {kindLabels[kind]()}
      </h3>
      {items.length > maxShown ? (
        <Disclosure title={m.packageDependenciesCount({ count: items.length })}>{list}</Disclosure>
      ) : (
        list
      )}
    </div>
  );
}
