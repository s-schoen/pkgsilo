import IconAlertCircle from "@tabler/icons-react/icons/IconAlertCircle";
import IconAlertTriangle from "@tabler/icons-react/icons/IconAlertTriangle";
import IconInfoCircle from "@tabler/icons-react/icons/IconInfoCircle";
import { useId } from "react";

import { Disclosure } from "@/components/ui/disclosure";
import { Link } from "@/components/ui/link";
import { attentionItems } from "@/features/dashboard/utils/attention-items.ts";
import { useRoutePreload } from "@/hooks/use-route-preload.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import { routeHref } from "@/utils/route-href.ts";

import type { PackageOverviewResponseRepositoriesItem } from "@/api/gen/client/model/packageOverviewResponseRepositoriesItem.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";
import type { SigningKeyResponse } from "@/api/gen/client/model/signingKeyResponse.ts";
import type { AttentionItem } from "@/features/dashboard/utils/attention-items.ts";

import styles from "@/features/dashboard/components/needs-attention.module.css";

type NeedsAttentionProps = {
  // The repositories and the signing keys that the actor may read, the keys undefined if they failed
  // to load.
  repositories: ReadonlyArray<RepositoryResponse>;
  signingKeys: ReadonlyArray<SigningKeyResponse> | undefined;
  // The package numbers per repository, undefined if the actor may read no packages, or if they
  // failed to load.
  overview: ReadonlyArray<PackageOverviewResponseRepositoriesItem> | undefined;
  // The time that decides which keys have expired, or do soon.
  now: Date;
};

// How each kind of item looks. The icons differ in shape and the text names the problem, so that
// the color isn't all that tells them apart.
const looks = {
  missingKeys: { icon: IconAlertTriangle, className: styles.warning },
  expiredKey: { icon: IconAlertCircle, className: styles.danger },
  expiringKey: { icon: IconAlertTriangle, className: styles.warning },
  unsignedRepositories: { icon: IconAlertTriangle, className: styles.warning },
  unpublishedPackages: { icon: IconInfoCircle, className: styles.neutral },
} as const;

// The dashboard's items that need attention, the most urgent first: a line per signing key that
// expired or expires soon, and one line each, which expands to links, for the unsigned repositories
// and the unpublished packages. Signing keys that failed to load have a line that says so. It's a
// plain list, not an alert, so that a screen reader isn't interrupted whenever the data refreshes.
// Without items, the section hides.
export function NeedsAttention({ now, ...data }: NeedsAttentionProps) {
  const headingId = useId();
  const items = attentionItems({ ...data, now });

  if (items.length === 0) {
    return null;
  }
  return (
    <section className={styles.section} aria-labelledby={headingId}>
      <h2 id={headingId} className={styles.heading}>
        {m.dashboardAttention()}
      </h2>
      <ul className={styles.list}>
        {items.map((item) => {
          const { icon: Icon, className } = looks[item.kind];
          return (
            <li key={"key" in item ? item.key.id : item.kind} className={styles.row}>
              <Icon aria-hidden className={`${styles.icon} ${className}`} />
              <div className={styles.content}>
                <Item item={item} />
              </div>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

// The text of an item, with its links.
function Item({ item }: { item: AttentionItem }) {
  switch (item.kind) {
    case "missingKeys":
      return m.dashboardKeysMissing();
    case "expiredKey":
    case "expiringKey":
      return <KeyItem item={item} />;
    case "unsignedRepositories":
      return (
        <Disclosure title={m.dashboardUnsignedRepositories({ count: item.repositories.length })}>
          <ul className={styles.repositories}>
            {item.repositories.map(({ id, name }) => (
              <li key={id}>
                <PreloadingLink href={routeHref("/repositories/$id", { id })}>
                  {name}
                </PreloadingLink>
              </li>
            ))}
          </ul>
        </Disclosure>
      );
    case "unpublishedPackages":
      return (
        <Disclosure title={m.dashboardUnpublishedPackages({ count: item.count })}>
          <ul className={styles.repositories}>
            {item.repositories.map(({ id, name, count }) => (
              <li key={id} className={styles.repository}>
                <PreloadingLink
                  href={routeHref(
                    "/repositories/$id",
                    { id },
                    { tab: "packages", publication: "unpublished" },
                  )}
                >
                  {name}
                </PreloadingLink>
                <span className={styles.detail}>{m.dashboardPackageCount({ count })}</span>
              </li>
            ))}
          </ul>
        </Disclosure>
      );
  }
}

type KeyItemProps = {
  item: Extract<AttentionItem, { kind: "expiredKey" | "expiringKey" }>;
};

// A signing key's line: the link to the key says when it expired or expires, before the names of
// the repositories that it signs.
function KeyItem({ item: { kind, key, expiresAt, repositories } }: KeyItemProps) {
  const locale = getLocale();
  const date = new Intl.DateTimeFormat(locale, { dateStyle: "medium" }).format(new Date(expiresAt));
  const names = new Intl.ListFormat(locale).format(repositories.map(({ name }) => name));

  return (
    <div className={styles.key}>
      <PreloadingLink href={routeHref("/signing-keys/$id", { id: key.id })}>
        {kind === "expiredKey"
          ? m.dashboardKeyExpired({ name: key.name, date })
          : m.dashboardKeyExpires({ name: key.name, date })}
      </PreloadingLink>
      <span className={styles.detail}>{m.dashboardKeySigns({ repositories: names })}</span>
    </div>
  );
}

// A link that preloads its page on the user's intent.
function PreloadingLink({
  href,
  children,
}: {
  href: ReturnType<typeof routeHref>;
  children: string;
}) {
  return (
    <Link href={href} {...useRoutePreload(href)}>
      {children}
    </Link>
  );
}
