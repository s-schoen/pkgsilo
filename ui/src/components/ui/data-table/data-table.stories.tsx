import IconBan from "@tabler/icons-react/icons/IconBan";
import IconCalendar from "@tabler/icons-react/icons/IconCalendar";
import IconCircleCheck from "@tabler/icons-react/icons/IconCircleCheck";
import IconCircleX from "@tabler/icons-react/icons/IconCircleX";
import IconClock from "@tabler/icons-react/icons/IconClock";
import IconKey from "@tabler/icons-react/icons/IconKey";
import IconShield from "@tabler/icons-react/icons/IconShield";
import IconUser from "@tabler/icons-react/icons/IconUser";
import IconUserMinus from "@tabler/icons-react/icons/IconUserMinus";
// Only the package root exports RouterProvider.
import { RouterProvider } from "react-aria-components";
import { expect, fireEvent, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { AppLayout } from "@/components/layouts/app-layout.tsx";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type {
  DataTableBulkAction,
  DataTableColumnDef,
  DataTableGroupingOption,
  DataTableProps,
} from "@/components/ui/data-table";

type Status = "active" | "expired" | "revoked";

type ApiKey = {
  id: string;
  name: string;
  status: Status;
  owner: string;
  // The owner's id, where two owners share a name.
  ownerId?: string;
  scopes: number;
  // Missing where the API leaves it out.
  created?: string;
};

// The sample's texts, where a page passes messages.
const text = {
  label: "API keys",
  name: "Name",
  status: "Status",
  owner: "Owner",
  scopes: "Scopes",
  created: "Created",
  active: "Active",
  expired: "Expired",
  revoked: "Revoked",
  empty: "No API keys yet. Create one to publish packages from CI.",
  revoke: "Revoke",
  remove: "Remove",
  removeDescription: "The keys stay; only the team loses them.",
  emptyMessage: "No API keys yet.",
  create: "New API key",
};

const keys: Array<ApiKey> = [
  {
    id: "k1",
    name: "ci-publish",
    status: "active",
    owner: "ci-bot",
    scopes: 3,
    created: "2026-10-02",
  },
  {
    id: "k2",
    name: "deploy-staging",
    status: "active",
    owner: "alice",
    scopes: 1,
    created: "2026-09-14",
  },
  {
    id: "k3",
    name: "backup-mirror",
    status: "expired",
    owner: "bob",
    scopes: 2,
    created: "2026-03-30",
  },
  {
    id: "k4",
    name: "legacy-uploader",
    status: "revoked",
    owner: "ci-bot",
    scopes: 5,
    created: "2025-12-01",
  },
  {
    id: "k5",
    name: "release-signing",
    status: "active",
    owner: "alice",
    scopes: 4,
    created: "2026-11-20",
  },
];

const statusBadges = {
  active: { variant: "success", label: text.active, icon: IconCircleCheck },
  expired: { variant: "warning", label: text.expired, icon: IconClock },
  revoked: { variant: "danger", label: text.revoked, icon: IconCircleX },
} as const;

// The owners' identities, as an owner's preview card shows them.
const owners: Partial<Record<string, { displayName: string }>> = {
  alice: { displayName: "Alice Liddell" },
  bob: { displayName: "Bob Marley" },
  "ci-bot": { displayName: "CI Bot" },
};

// An owner's card: their picture, or their initials while they have none, their display name and
// their username.
function OwnerCard({ username }: { username: string }) {
  const displayName = owners[username]?.displayName ?? username;
  const initials = displayName
    .split(" ")
    .map((part) => part.at(0)?.toUpperCase())
    .join("")
    .slice(0, 2);

  return (
    <div style={{ display: "flex", gap: "var(--space-2)", alignItems: "center" }}>
      <span
        aria-hidden
        style={{
          display: "grid",
          placeItems: "center",
          inlineSize: "var(--control-height-md)",
          blockSize: "var(--control-height-md)",
          fontSize: "var(--font-size-xs)",
          fontWeight: "var(--font-weight-semibold)",
          color: "var(--color-text-secondary)",
          background: "var(--color-layer-3)",
          borderRadius: "var(--radius-full)",
        }}
      >
        {initials}
      </span>
      <span style={{ display: "flex", flexDirection: "column" }}>
        <strong>{displayName}</strong>
        <span style={{ color: "var(--color-text-tertiary)" }}>{username}</span>
      </span>
    </div>
  );
}

const columns: Array<DataTableColumnDef<ApiKey>> = [
  {
    id: "icon",
    meta: { placement: "leading" },
    cell: () => <IconKey aria-hidden />,
  },
  {
    accessorKey: "name",
    meta: { label: () => text.name, placement: "title" },
  },
  {
    accessorKey: "status",
    meta: {
      label: () => text.status,
      placement: "property",
      filterVariant: "select",
      options: (["active", "expired", "revoked"] as const).map((status) => ({
        value: status,
        label: () => statusBadges[status].label,
        icon: statusBadges[status].icon,
      })),
    },
    cell: ({ row }) => {
      const badge = statusBadges[row.original.status];
      return (
        <Badge variant={badge.variant} icon={badge.icon}>
          {badge.label}
        </Badge>
      );
    },
  },
  {
    accessorKey: "owner",
    meta: {
      label: () => text.owner,
      placement: "property",
      filterVariant: "select",
      options: ["alice", "bob", "ci-bot"].map((owner) => ({ value: owner, label: owner })),
    },
    cell: ({ row }) => (
      <Badge variant="property" icon={IconUser}>
        {row.original.owner}
      </Badge>
    ),
    // The owner's card shows their identity, and a click on the chip opens it: not bob's, who
    // stands for an owner that the actor can't read, whose chip opens the row.
    preview: {
      content: (key) => <OwnerCard username={key.owner} />,
      href: (key) =>
        key.owner === "bob" ? undefined : routeHref("/identities/$id", { id: key.owner }),
    },
  },
  {
    accessorKey: "scopes",
    meta: { label: () => text.scopes, placement: "property", filterVariant: "number" },
    // At least as many scopes as the filter says.
    filterFn: (row, _columnId, minimum: string) => row.original.scopes >= Number(minimum),
    cell: ({ row }) => (
      <Badge variant="property" icon={IconShield}>
        {String(row.original.scopes)}
      </Badge>
    ),
  },
  {
    accessorKey: "created",
    meta: { label: () => text.created, placement: "property" },
    cell: ({ row }) => (
      <Badge variant="property" icon={IconCalendar}>
        {String(row.original.created)}
      </Badge>
    ),
  },
];

// A route of the app, as getRowHref returns it.
type Href = ReturnType<NonNullable<DataTableProps<ApiKey>["getRowHref"]>>;

// The data table over the sample's API keys, as a page renders it.
function ApiKeyTable(props: Partial<DataTableProps<ApiKey>>) {
  return (
    <DataTable
      label={text.label}
      columns={columns}
      rows={keys}
      getRowId={(key) => key.id}
      // No route shows a key yet: the cast stands in for a route such as /keys/$keyId.
      getRowHref={(key) => `/keys/${key.id}` as Href}
      {...props}
    />
  );
}

const navigate = fn();

const meta = preview.meta({
  component: ApiKeyTable,
  args: { onFilterStateChange: fn() },
  // Rows and columns are data, which the controls can't edit.
  argTypes: {
    rows: { control: false },
    columns: { control: false },
    emptyState: { control: false },
  },
  decorators: [
    // On the page's surface, as AppLayout's page frame shows it.
    (Story) => (
      <RouterProvider navigate={navigate}>
        <div style={{ background: "var(--color-surface-1)" }}>
          <Story />
        </div>
      </RouterProvider>
    ),
  ],
  beforeEach: () => {
    navigate.mockClear();
  },
});

function rowNames(grid: HTMLElement) {
  return within(grid)
    .getAllByRole("row")
    .map((row) => row.getAttribute("aria-label"));
}

// The keys as rows: an icon, the name as a link, and the properties as chips at the end. Without
// anything to do with them, the rows aren't selectable.
export const Default = meta.story({
  play: async ({ canvas }) => {
    await expect(canvas.queryByRole("checkbox")).not.toBeInTheDocument();
    const grid = canvas.getByRole("grid", { name: text.label });
    await expect(rowNames(grid)).toEqual(keys.map((key) => key.name));
    const row = canvas.getByRole("row", { name: "ci-publish" });
    await expect(within(row).getByRole("link", { name: "ci-publish" })).toBeVisible();
    await expect(within(row).getByText(text.active)).toBeVisible();
    await expect(within(row).getByText("ci-bot")).toBeVisible();
  },
});

// The search narrows the rows to those with a cell that contains the text.
export const Search = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.type(canvas.getByRole("searchbox", { name: m.dataTableSearch() }), "alice");

    const grid = canvas.getByRole("grid", { name: text.label });
    await expect(rowNames(grid)).toEqual(["deploy-staging", "release-signing"]);
    await expect(args.onFilterStateChange).toHaveBeenLastCalledWith(
      expect.objectContaining({ globalFilter: "alice" }),
    );
  },
});

// An option of the Filters popover narrows the rows and shows a chip, whose button clears it.
export const FilterAndClearChip = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.dataTableFilters() }));
    const dialog = await screen.findByRole("dialog", { name: m.dataTableFilters() });
    await userEvent.click(within(dialog).getByRole("option", { name: text.revoked }));
    await userEvent.keyboard("{Escape}");
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });

    const grid = canvas.getByRole("grid", { name: text.label });
    await expect(rowNames(grid)).toEqual(["legacy-uploader"]);
    await expect(
      canvas.getByRole("button", { name: m.dataTableFiltersCount({ count: 1 }) }),
    ).toBeVisible();
    const chips = canvas.getByRole("grid", { name: m.dataTableActiveFilters() });
    await expect(
      within(chips).getByRole("row", { name: `${text.status}: ${text.revoked}` }),
    ).toBeVisible();

    await userEvent.click(within(chips).getByRole("button"));

    await expect(rowNames(canvas.getByRole("grid", { name: text.label }))).toHaveLength(
      keys.length,
    );
    await expect(
      canvas.queryByRole("grid", { name: m.dataTableActiveFilters() }),
    ).not.toBeInTheDocument();
    await expect(canvas.getByRole("searchbox", { name: m.dataTableSearch() })).toHaveFocus();
  },
});

// A number filter in the Filters popover: keys with at least that many scopes.
export const NumberFilter = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.dataTableFilters() }));
    const dialog = await screen.findByRole("dialog", { name: m.dataTableFilters() });
    await userEvent.type(within(dialog).getByRole("textbox", { name: text.scopes }), "4");

    await expect(rowNames(canvas.getByRole("grid", { name: text.label }))).toEqual([
      "legacy-uploader",
      "release-signing",
    ]);
    await expect(canvas.getByRole("row", { name: `${text.scopes}: 4` })).toBeInTheDocument();
  },
});

// The Display popover orders the rows by a column, and its button reverses the order.
export const OrderBy = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.dataTableDisplay() }));
    const dialog = await screen.findByRole("dialog", { name: m.dataTableDisplay() });
    await expect(
      within(dialog).getByRole("button", { name: m.dataTableAscending() }),
    ).toBeDisabled();

    await userEvent.click(
      within(dialog).getByRole("button", { name: new RegExp(m.dataTableOrderBy()) }),
    );
    await userEvent.click(await screen.findByRole("option", { name: text.name }));

    const grid = canvas.getByRole("grid", { name: text.label });
    await expect(rowNames(grid)).toEqual(keys.map((key) => key.name).toSorted());

    await userEvent.click(within(dialog).getByRole("button", { name: m.dataTableAscending() }));

    await expect(rowNames(grid)).toEqual(
      keys
        .map((key) => key.name)
        .toSorted()
        .toReversed(),
    );
    await expect(
      within(dialog).getByRole("button", { name: m.dataTableDescending() }),
    ).toBeEnabled();
  },
});

// A property's toggle in the Display popover hides its chips from every row.
export const HideProperty = meta.story({
  play: async ({ canvas, userEvent }) => {
    const row = canvas.getByRole("row", { name: "ci-publish" });
    await expect(within(row).getByText("ci-bot")).toBeVisible();

    await userEvent.click(canvas.getByRole("button", { name: m.dataTableDisplay() }));
    const dialog = await screen.findByRole("dialog", { name: m.dataTableDisplay() });
    const owner = within(dialog).getByRole("button", { name: text.owner });
    await expect(owner).toHaveAttribute("aria-pressed", "true");
    await userEvent.click(owner);

    await expect(owner).toHaveAttribute("aria-pressed", "false");
    await expect(
      within(canvas.getByRole("row", { name: "ci-publish" })).queryByText("ci-bot"),
    ).not.toBeInTheDocument();
  },
});

// Without display options, as a short list in a page's tab: the toolbar keeps the search, but has
// no Display popover.
export const WithoutDisplayOptions = meta.story({
  args: { hasDisplayOptions: false },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("searchbox", { name: m.dataTableSearch() })).toBeVisible();
    await expect(
      canvas.queryByRole("button", { name: m.dataTableDisplay() }),
    ).not.toBeInTheDocument();
  },
});

// The list's own action at the toolbar's end, as a list in a page's tab has.
export const WithToolbarActions = meta.story({
  args: { hasDisplayOptions: false, toolbarActions: <Button>{text.create}</Button> },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("button", { name: text.create })).toBeVisible();
  },
});

// The keyboard: the rows are one tab stop after the toolbar, the arrow keys move between the rows
// and into a row's link, and Enter follows the row's link.
export const Keyboard = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("searchbox", { name: m.dataTableSearch() }));
    await userEvent.tab();
    await expect(canvas.getByRole("button", { name: m.dataTableFilters() })).toHaveFocus();
    await userEvent.tab();
    await userEvent.tab();
    await expect(canvas.getByRole("row", { name: "ci-publish" })).toHaveFocus();

    await userEvent.keyboard("{ArrowDown}");
    const second = canvas.getByRole("row", { name: "deploy-staging" });
    await expect(second).toHaveFocus();

    await userEvent.keyboard("{ArrowRight}");
    await expect(within(second).getByRole("link", { name: "deploy-staging" })).toHaveFocus();

    await userEvent.keyboard("{ArrowLeft}{ArrowDown}{Enter}");
    await expect(canvas.getByRole("row", { name: "backup-mirror" })).toHaveFocus();
    await expect(navigate).toHaveBeenCalledWith("/keys/k3", undefined);
  },
});

// With onRowAction, a click on the row or its title, or Enter, opens the row (as a peek) instead
// of following the link.
export const RowAction = meta.story({
  args: { onRowAction: fn() },
  play: async ({ args, canvas, userEvent }) => {
    const row = canvas.getByRole("row", { name: "backup-mirror" });
    await userEvent.click(within(row).getByText(text.expired));
    await expect(args.onRowAction).toHaveBeenLastCalledWith(keys[2]);

    await userEvent.click(within(row).getByRole("link", { name: "backup-mirror" }));
    await expect(args.onRowAction).toHaveBeenCalledTimes(2);
    await expect(navigate).not.toHaveBeenCalled();

    await userEvent.keyboard("{ArrowLeft}{ArrowDown}{Enter}");
    await expect(args.onRowAction).toHaveBeenLastCalledWith(keys[3]);
  },
});

// A property chip names its column in a card while the pointer rests on it; a screen reader reads
// the column's name with the chip.
export const PropertyPreviewOnHover = meta.story({
  play: async ({ canvas, canvasElement, userEvent }) => {
    const row = canvas.getByRole("row", { name: "ci-publish" });
    const scopes = within(row).getByRole("button", { name: `${text.scopes}: 3` });
    // React Aria opens a preview on hover only while the pointer is the user's last input.
    await userEvent.click(canvasElement);

    await userEvent.hover(scopes);

    const card = await screen.findByRole("dialog", { name: text.scopes }, { timeout: 2000 });
    await expect(card).toHaveTextContent(text.scopes);

    await userEvent.unhover(scopes);
    await userEvent.pointer({
      target: document.body,
      coords: { clientX: window.innerWidth - 1, clientY: window.innerHeight - 1 },
    });
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  },
});

// A column's preview adds its own content to the card, as the owner's identity, and a link of its
// own: a click on the owner's chip opens the owner, not the row.
export const PropertyPreviewWithContent = meta.story({
  args: { onRowAction: fn() },
  play: async ({ args, canvas, canvasElement, userEvent }) => {
    const row = canvas.getByRole("row", { name: "ci-publish" });
    const owner = within(row).getByRole("link", { name: `${text.owner}: ci-bot` });
    await userEvent.click(canvasElement);

    await userEvent.hover(owner);

    const card = await screen.findByRole("dialog", { name: text.owner }, { timeout: 2000 });
    await expect(card).toHaveTextContent("CI Bot");

    await userEvent.click(owner);

    await expect(navigate).toHaveBeenCalledWith("/identities/ci-bot", undefined);
    await expect(args.onRowAction).not.toHaveBeenCalled();
  },
});

// A chip whose row has no link of its own, as bob's, opens the row, as a click beside it does.
export const PropertyPreviewWithoutLink = meta.story({
  args: { onRowAction: fn() },
  play: async ({ args, canvas, userEvent }) => {
    const row = canvas.getByRole("row", { name: "backup-mirror" });
    await expect(
      within(row).queryByRole("link", { name: `${text.owner}: bob` }),
    ).not.toBeInTheDocument();

    await userEvent.click(within(row).getByRole("button", { name: `${text.owner}: bob` }));

    await expect(args.onRowAction).toHaveBeenCalledWith(expect.objectContaining({ id: "k3" }));
  },
});

// The title of a row without a link has the card of its column's preview too, where there's content
// for the row: the name of the first key, not of the others.
export const TitlePreview = meta.story({
  args: {
    getRowHref: undefined,
    columns: columns.map((column) =>
      column.meta?.placement === "title"
        ? {
            ...column,
            preview: { content: (key: ApiKey) => (key.id === "k1" ? key.name : undefined) },
          }
        : column,
    ),
  },
  play: async ({ canvas, canvasElement, userEvent }) => {
    const name = canvas.getByText("ci-publish");
    await expect(canvas.getByText("backup-mirror").closest("button")).toBeNull();
    await userEvent.click(canvasElement);

    await userEvent.hover(name);

    const card = await screen.findByRole("dialog", {}, { timeout: 2000 });
    await expect(card).toHaveTextContent("ci-publish");
  },
});

// The arrow keys reach the chips from the row; the focus opens a chip's card after the same delay
// as the pointer, Escape closes it, and Enter on a chip without a link of its own opens the row.
export const PropertyPreviewWithKeyboard = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("searchbox", { name: m.dataTableSearch() }));
    await userEvent.tab();
    await userEvent.tab();
    await userEvent.tab();
    const row = canvas.getByRole("row", { name: "ci-publish" });
    await expect(row).toHaveFocus();

    await userEvent.keyboard("{ArrowRight}{ArrowRight}");
    const status = within(row).getByRole("button", { name: `${text.status}: ${text.active}` });
    await expect(status).toHaveFocus();
    const card = await screen.findByRole("dialog", { name: text.status }, { timeout: 2000 });
    // It enters with a transition, from opacity 0.
    await waitFor(async () => {
      await expect(card).toBeVisible();
    });

    await userEvent.keyboard("{Escape}");
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    await expect(status).toHaveFocus();

    await userEvent.keyboard("{Enter}");
    await expect(navigate).toHaveBeenCalledWith("/keys/k1", undefined);
  },
});

// The row that's open, as the one of a peek, takes the accent's tint.
export const ActiveRow = meta.story({
  args: { onRowAction: fn(), isRowActive: (key: ApiKey) => key.id === "k2" },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("row", { name: "deploy-staging" })).toHaveAttribute(
      "data-active",
      "true",
    );
    await expect(canvas.getByRole("row", { name: "ci-publish" })).not.toHaveAttribute(
      "data-active",
    );
  },
});

// While the rows load: placeholders in a list that says it's busy.
export const Loading = meta.story({
  args: { isLoading: true },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("grid", { name: text.label })).toHaveAttribute(
      "aria-busy",
      "true",
    );
  },
});

const retried = fn();

// The rows failed to load: the table says so, instead of claiming that there are none, and the
// button loads them again.
export const LoadFailed = meta.story({
  args: { rows: [], loadFailure: { isRetrying: false, onRetry: retried } },
  beforeEach: () => {
    retried.mockClear();
  },
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByRole("alert")).toHaveTextContent(m.dataTableLoadFailed());
    await expect(canvas.queryByText(m.dataTableEmpty())).not.toBeInTheDocument();

    await userEvent.click(canvas.getByRole("button", { name: m.tryAgain() }));

    await expect(retried).toHaveBeenCalledOnce();
  },
});

// While they load again, the button is pending.
export const LoadRetrying = meta.story({
  args: { rows: [], loadFailure: { isRetrying: true, onRetry: retried } },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("progressbar", { name: m.loading() })).toBeVisible();
  },
});

const created = fn();

// No rows at all.
export const Empty = meta.story({
  args: { rows: [] },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.dataTableEmpty())).toBeVisible();
  },
});

// No rows, with the page's own empty state.
export const CustomEmpty = meta.story({
  args: { rows: [], emptyState: <p>{text.empty}</p> },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(text.empty)).toBeVisible();
    await expect(canvas.queryByText(m.dataTableEmpty())).not.toBeInTheDocument();
  },
});

// No rows, with the library's empty state and the page's button that creates the first one.
export const EmptyWithAction = meta.story({
  args: {
    rows: [],
    emptyState: (
      <DataTableEmptyState icon={IconKey} message={text.emptyMessage}>
        <Button onPress={created}>{text.create}</Button>
      </DataTableEmptyState>
    ),
  },
  beforeEach: () => {
    created.mockClear();
  },
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByText(text.emptyMessage)).toBeVisible();

    await userEvent.click(canvas.getByRole("button", { name: text.create }));

    await expect(created).toHaveBeenCalledOnce();
  },
});

// Filters that hide every row: Clear filters goes back to the defaults.
export const FilteredToNothing = meta.story({
  play: async ({ canvas, userEvent }) => {
    const search = canvas.getByRole("searchbox", { name: m.dataTableSearch() });
    await userEvent.type(search, "nothing-matches");
    await expect(canvas.getByText(m.dataTableNoMatches())).toBeVisible();

    await userEvent.click(canvas.getByRole("button", { name: m.dataTableClearFilters() }));

    await expect(rowNames(canvas.getByRole("grid", { name: text.label }))).toHaveLength(
      keys.length,
    );
    await expect(search).toHaveValue("");
  },
});

// Rows that the page's default filters hide are the page's empty state, not a filtered one.
export const DefaultFiltersMatchNothing = meta.story({
  args: {
    rows: keys.filter((key) => key.status !== "revoked"),
    defaultFilterState: { globalFilter: "", selectFilters: { status: ["revoked"] } },
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByText(m.dataTableEmpty())).toBeVisible();
    await expect(canvas.queryByText(m.dataTableNoMatches())).not.toBeInTheDocument();
  },
});

// A narrow screen: the toolbar wraps, and a row's properties wrap below its title.
export const Narrow = meta.story({
  render: (args) => (
    <div style={{ inlineSize: "22rem" }}>
      <ApiKeyTable {...args} />
    </div>
  ),
  play: async ({ canvas }) => {
    const row = canvas.getByRole("row", { name: "ci-publish" });
    const title = within(row).getByRole("link", { name: "ci-publish" }).getBoundingClientRect();
    const owner = within(row).getByText("ci-bot").getBoundingClientRect();
    await expect(owner.top).toBeGreaterThanOrEqual(title.bottom);
  },
});

// Whether two boxes share any room.
function overlap(left: DOMRect, right: DOMRect) {
  return (
    left.left < right.right &&
    right.left < left.right &&
    left.top < right.bottom &&
    right.top < left.bottom
  );
}

// A phone's width with active filters and a selected row: the chips keep their values and take a line
// of their own, nothing of the toolbar overlaps, and it stays as wide as the list.
export const NarrowWithSelection = meta.story({
  args: {
    onDelete: fn(),
    defaultFilterState: {
      globalFilter: "",
      selectFilters: { status: ["active"], owner: ["ci-bot"] },
    },
  },
  render: (args) => (
    <div data-testid="frame" style={{ inlineSize: "22rem" }}>
      <ApiKeyTable {...args} />
    </div>
  ),
  play: async ({ canvas, userEvent }) => {
    // The chips are rows of a grid of their own.
    const rows = within(canvas.getByRole("grid", { name: text.label }));
    await userEvent.click(selectionBox(rows.getByRole("row", { name: "ci-publish" })));

    const frame = canvas.getByTestId("frame");
    await expect(frame.scrollWidth).toBeLessThanOrEqual(frame.clientWidth);
    const chips = within(
      canvas.getByRole("grid", { name: m.dataTableActiveFilters() }),
    ).getAllByRole("row");
    await expect(chips).toHaveLength(2);
    const others = [
      canvas.getByRole("searchbox", { name: m.dataTableSearch() }),
      canvas.getByText(m.dataTableSelected({ count: 1 })),
      canvas.getByRole("button", { name: m.dataTableFiltersCount({ count: 2 }) }),
      canvas.getByRole("button", { name: m.dataTableDisplay() }),
    ];
    for (const chip of chips) {
      for (const other of others) {
        await expect(overlap(chip.getBoundingClientRect(), other.getBoundingClientRect())).toBe(
          false,
        );
      }
    }
    const value = within(chips[0]).getByText(text.active);
    await expect(value.scrollWidth).toBeLessThanOrEqual(value.clientWidth);
  },
});

// A long value stays within its row, whose chip cuts it short.
export const LongProperty = meta.story({
  args: {
    rows: [{ ...keys[0], owner: "an-owner-without-spaces-".repeat(4) }],
  },
  render: (args) => (
    <div style={{ inlineSize: "22rem" }}>
      <ApiKeyTable {...args} />
    </div>
  ),
  play: async ({ canvas }) => {
    const row = canvas.getByRole("row").getBoundingClientRect();
    const owner = canvas.getByText(/an-owner/).getBoundingClientRect();
    await expect(owner.left).toBeGreaterThanOrEqual(row.left);
    await expect(owner.right).toBeLessThanOrEqual(row.right);
  },
});

// Enough keys to scroll the window.
const manyKeys = Array.from({ length: 8 }, (_, round) =>
  keys.map((key) => ({ ...key, id: `${key.id}-${round}`, name: `${key.name}-${round}` })),
).flat();

// On a page of the app: the table reaches the edges of the page's frame, below the page's title,
// and its toolbar sticks to the top of the window while the rows scroll below it.
export const InPage = meta.story({
  args: { rows: manyKeys },
  parameters: { layout: "fullscreen" },
  render: (args) => (
    <AppLayout navigation={() => null}>
      <h1>{text.label}</h1>
      <ApiKeyTable {...args} />
    </AppLayout>
  ),
  play: async ({ canvas }) => {
    const main = canvas.getByRole("main");
    const grid = canvas.getByRole("grid", { name: text.label });
    const frame = main.getBoundingClientRect();
    const rows = grid.getBoundingClientRect();
    // The frame's border is all that's left on either side.
    await expect(rows.left - frame.left).toBeLessThanOrEqual(1);
    await expect(frame.right - rows.right).toBeLessThanOrEqual(1);

    const search = canvas.getByRole("searchbox", { name: m.dataTableSearch() });
    window.scrollTo({ top: document.documentElement.scrollHeight });
    // The page's title has scrolled away; the toolbar's search is still in view.
    await waitFor(async () => {
      await expect(Math.round(search.getBoundingClientRect().top)).toBeGreaterThanOrEqual(0);
    });
    await expect(
      canvas.getByRole("heading", { name: text.label }).getBoundingClientRect().bottom,
    ).toBeLessThan(0);
    window.scrollTo({ top: 0 });
  },
});

// Revokes the active keys among the selected ones.
const revoke = fn<(rows: Array<ApiKey>) => void>();
const bulkActions: Array<DataTableBulkAction<ApiKey>> = [
  {
    label: () => text.revoke,
    icon: IconBan,
    appliesTo: (key) => key.status === "active",
    onAction: revoke,
  },
];

// The args of a table whose rows are selectable: they can be revoked and deleted.
const selectable = { bulkActions, onDelete: fn() };

function selectedCount(count: number) {
  return m.dataTableSelected({ count });
}

function selectionBox(row: HTMLElement) {
  return within(row).getByRole("checkbox");
}

// How visible a row's selection box is: the product of the opacities up to the row, since a
// parent's opacity isn't inherited by the computed style.
function boxOpacity(row: HTMLElement) {
  let opacity = 1;
  for (let node: HTMLElement | null = selectionBox(row); node && node !== row;) {
    opacity *= Number(getComputedStyle(node).opacity);
    node = node.parentElement;
  }
  return opacity;
}

// A row's box shows on hover and selects it; once a row is selected, every box shows, a click on a
// row toggles it, and Shift+click selects the rows up to it. The clear button ends the selection.
export const SelectWithPointer = meta.story({
  args: selectable,
  beforeEach: () => {
    revoke.mockClear();
  },
  play: async ({ canvas, userEvent }) => {
    const first = canvas.getByRole("row", { name: "ci-publish" });
    const last = canvas.getByRole("row", { name: "release-signing" });
    await expect(boxOpacity(last)).toBe(0);
    await userEvent.hover(last);
    await waitFor(async () => {
      await expect(boxOpacity(last)).toBe(1);
    });
    await userEvent.unhover(last);

    await userEvent.click(selectionBox(first));
    await expect(selectionBox(first)).toBeChecked();
    await expect(first).toHaveAttribute("aria-selected", "true");
    await expect(canvas.getByText(selectedCount(1))).toBeVisible();
    await expect(navigate).not.toHaveBeenCalled();

    // Away from the first row, the other rows' boxes still show.
    const third = canvas.getByRole("row", { name: "backup-mirror" });
    await userEvent.unhover(first);
    await waitFor(async () => {
      await expect(boxOpacity(third)).toBe(1);
    });

    // Each call of userEvent starts with no key held: one session holds Shift through the click.
    const session = userEvent.setup({});
    await session.keyboard("{Shift>}");
    await session.click(within(third).getByText(text.expired));
    await session.keyboard("{/Shift}");
    await expect(canvas.getByText(selectedCount(3))).toBeVisible();
    await expect(canvas.getByRole("row", { name: "deploy-staging" })).toHaveAttribute(
      "aria-selected",
      "true",
    );

    // A plain click on a selected row unselects it rather than opening it.
    await userEvent.click(within(third).getByText(text.expired));
    await expect(canvas.getByText(selectedCount(2))).toBeVisible();
    await expect(navigate).not.toHaveBeenCalled();

    await userEvent.click(canvas.getByRole("button", { name: m.dataTableClearSelection() }));
    await expect(canvas.queryByText(selectedCount(2))).not.toBeInTheDocument();
    await expect(first).toHaveAttribute("aria-selected", "false");
    // The focus moves from the gone button to the rows.
    await expect(canvas.getByRole("grid", { name: text.label })).toContainElement(
      document.activeElement as HTMLElement,
    );
  },
});

// Space selects the focused row, and Ctrl+A every row; Escape clears the selection.
export const SelectWithKeyboard = meta.story({
  args: selectable,
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("searchbox", { name: m.dataTableSearch() }));
    await userEvent.tab();
    await userEvent.tab();
    await userEvent.tab();
    const first = canvas.getByRole("row", { name: "ci-publish" });
    await expect(first).toHaveFocus();
    await waitFor(async () => {
      await expect(boxOpacity(first)).toBe(1);
    });

    await userEvent.keyboard(" ");
    await userEvent.keyboard("{ArrowDown} ");
    await expect(canvas.getByText(selectedCount(2))).toBeVisible();
    await expect(navigate).not.toHaveBeenCalled();

    await userEvent.keyboard("{Control>}a{/Control}");
    await expect(canvas.getByText(selectedCount(keys.length))).toBeVisible();

    await userEvent.keyboard("{Escape}");
    await expect(canvas.queryByText(selectedCount(keys.length))).not.toBeInTheDocument();
  },
});

// Select all takes the rows that the filters keep, and the rows hidden later don't come back with
// the filter's end.
export const SelectAllFiltered = meta.story({
  args: selectable,
  play: async ({ canvas, userEvent }) => {
    const search = canvas.getByRole("searchbox", { name: m.dataTableSearch() });
    await userEvent.type(search, "alice");
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "deploy-staging" })));
    await userEvent.keyboard("{Control>}a{/Control}");
    await expect(canvas.getByText(selectedCount(2))).toBeVisible();

    await userEvent.clear(search);
    await expect(rowNames(canvas.getByRole("grid", { name: text.label }))).toHaveLength(
      keys.length,
    );
    await expect(canvas.getByText(selectedCount(2))).toBeVisible();
    await expect(canvas.getByRole("row", { name: "ci-publish" })).toHaveAttribute(
      "aria-selected",
      "false",
    );
  },
});

// A filter that hides a selected row takes it out of the selection for good.
export const SelectionClearedByFilter = meta.story({
  args: selectable,
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "ci-publish" })));
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "deploy-staging" })));
    await expect(canvas.getByText(selectedCount(2))).toBeVisible();

    const search = canvas.getByRole("searchbox", { name: m.dataTableSearch() });
    await userEvent.type(search, "alice");
    await expect(canvas.getByText(selectedCount(1))).toBeVisible();

    await userEvent.clear(search);
    await expect(canvas.getByText(selectedCount(1))).toBeVisible();
    await expect(canvas.getByRole("row", { name: "ci-publish" })).toHaveAttribute(
      "aria-selected",
      "false",
    );
  },
});

// A bulk action shows while one of the selected rows qualifies, and acts on those rows alone.
export const BulkAction = meta.story({
  args: selectable,
  beforeEach: () => {
    revoke.mockClear();
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "backup-mirror" })));
    await expect(canvas.getByText(selectedCount(1))).toBeVisible();
    await expect(canvas.queryByRole("button", { name: text.revoke })).not.toBeInTheDocument();

    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "ci-publish" })));
    await userEvent.click(canvas.getByRole("button", { name: text.revoke }));
    await expect(revoke).toHaveBeenCalledOnce();
    await expect(revoke).toHaveBeenCalledWith([keys[0]]);

    // Delete comes after the bulk actions.
    const buttons = canvas.getAllByRole("button").map((button) => button.textContent);
    await expect(buttons.indexOf(m.dataTableDelete())).toBeGreaterThan(
      buttons.indexOf(text.revoke),
    );
  },
});

// A revoke of a slow API, which the story ends: with an error, as a failed request would.
let finishRevoke: (error?: Error) => void = () => {};
const slowRevoke = fn(
  () =>
    new Promise<void>((resolve, reject) => {
      finishRevoke = (error) => {
        if (error) {
          reject(error);
        } else {
          resolve();
        }
      };
    }),
);

// While a bulk action runs, its button is pending, and no action starts again, from the toolbar or
// a row's menu, nor delete. If it fails, which it reports itself, the rows stay selected, and it can
// run again.
export const BulkActionRunning = meta.story({
  args: {
    onDelete: fn(),
    bulkActions: [
      {
        label: () => text.revoke,
        icon: IconBan,
        appliesTo: (key) => key.status === "active",
        onAction: slowRevoke,
      },
    ],
  },
  beforeEach: () => {
    slowRevoke.mockClear();
  },
  play: async ({ canvas, userEvent }) => {
    const row = canvas.getByRole("row", { name: "ci-publish" });
    await userEvent.click(selectionBox(row));
    const revokeButton = canvas.getByRole("button", { name: text.revoke });
    await userEvent.click(revokeButton);

    await expect(
      within(revokeButton).getByRole("progressbar", { name: m.loading() }),
    ).toBeVisible();
    await expect(canvas.getByRole("button", { name: m.dataTableDelete() })).toBeDisabled();
    await userEvent.click(revokeButton);
    const menu = await rightClick(userEvent, row);
    await userEvent.click(within(menu).getByRole("menuitem", { name: text.revoke }));
    await waitForMenuToClose();
    await expect(slowRevoke).toHaveBeenCalledOnce();

    finishRevoke(new Error("The API is down."));

    await waitFor(async () => {
      await expect(canvas.getByRole("button", { name: m.dataTableDelete() })).toBeEnabled();
    });
    await expect(canvas.getByText(selectedCount(1))).toBeVisible();
    await userEvent.click(canvas.getByRole("button", { name: text.revoke }));
    await expect(slowRevoke).toHaveBeenCalledTimes(2);
    finishRevoke();
  },
});

// Delete asks first, naming how many rows it deletes; confirming deletes them and ends the
// selection.
export const DeleteConfirmed = meta.story({
  args: selectable,
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "ci-publish" })));
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "backup-mirror" })));
    await userEvent.click(canvas.getByRole("button", { name: m.dataTableDelete() }));

    const dialog = await screen.findByRole("alertdialog", {
      name: m.dataTableDeleteTitle({ count: 2 }),
    });
    await userEvent.click(within(dialog).getByRole("button", { name: m.dataTableDelete() }));

    await expect(args.onDelete).toHaveBeenCalledOnce();
    await expect(args.onDelete).toHaveBeenCalledWith([keys[0], keys[2]]);
    await waitFor(async () => {
      await expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    });
    await expect(canvas.queryByText(selectedCount(2))).not.toBeInTheDocument();
  },
});

// Cancel deletes nothing and keeps the selection.
export const DeleteCancelled = meta.story({
  args: selectable,
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "ci-publish" })));
    await userEvent.click(canvas.getByRole("button", { name: m.dataTableDelete() }));

    const dialog = await screen.findByRole("alertdialog", {
      name: m.dataTableDeleteTitle({ count: 1 }),
    });
    await userEvent.click(within(dialog).getByRole("button", { name: m.cancel() }));

    await waitFor(async () => {
      await expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    });
    await expect(args.onDelete).not.toHaveBeenCalled();
    await expect(canvas.getByText(selectedCount(1))).toBeVisible();
  },
});

// The args of a table that deletes only the keys that are no longer active.
const deletesInactive = {
  bulkActions,
  onDelete: fn(),
  canDelete: (key: ApiKey) => key.status !== "active",
};

// With canDelete, Delete shows while one of the selected rows qualifies; the confirmation counts
// only those, and onDelete gets them alone.
export const DeleteMixedSelection = meta.story({
  args: deletesInactive,
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "ci-publish" })));
    await expect(canvas.getByText(selectedCount(1))).toBeVisible();
    await expect(
      canvas.queryByRole("button", { name: m.dataTableDelete() }),
    ).not.toBeInTheDocument();

    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "backup-mirror" })));
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "legacy-uploader" })));
    await userEvent.click(canvas.getByRole("button", { name: m.dataTableDelete() }));

    const dialog = await screen.findByRole("alertdialog", {
      name: m.dataTableDeleteTitle({ count: 2 }),
    });
    await userEvent.click(within(dialog).getByRole("button", { name: m.dataTableDelete() }));

    await expect(args.onDelete).toHaveBeenCalledOnce();
    await expect(args.onDelete).toHaveBeenCalledWith([keys[2], keys[3]]);
    await waitFor(async () => {
      await expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    });
    await expect(canvas.queryByText(selectedCount(3))).not.toBeInTheDocument();
  },
});

// With canDelete, a row's menu has Delete only when one of its rows qualifies: not on an active key
// alone, but on a selection with an expired one, whose Delete asks about that one alone.
export const ContextMenuMixedSelection = meta.story({
  args: deletesInactive,
  play: async ({ args, canvas, userEvent }) => {
    let menu = await rightClick(userEvent, canvas.getByRole("row", { name: "ci-publish" }));
    await expect(menuItemNames(menu)).toEqual([
      m.dataTableOpen(),
      m.dataTableOpenInNewTab(),
      text.revoke,
    ]);
    await userEvent.keyboard("{Escape}");
    await waitForMenuToClose();

    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "backup-mirror" })));
    menu = await rightClick(userEvent, canvas.getByRole("row", { name: "backup-mirror" }));
    await expect(menuItemNames(menu)).toEqual([text.revoke, m.dataTableDelete()]);

    await userEvent.click(within(menu).getByRole("menuitem", { name: m.dataTableDelete() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.dataTableDeleteTitle({ count: 1 }),
    });
    await userEvent.click(within(dialog).getByRole("button", { name: m.dataTableDelete() }));

    await expect(args.onDelete).toHaveBeenCalledWith([keys[2]]);
  },
});

// With deleteText, the delete has the page's words and icon, as "Remove" for rows that leave the list
// without being deleted: the selection's button, the row's menu and the confirmation use them.
export const DeleteWithOwnText = meta.story({
  args: {
    onDelete: fn(),
    deleteText: {
      label: () => text.remove,
      title: (count) => `Remove ${String(count)} keys from the team?`,
      description: () => text.removeDescription,
      icon: IconUserMinus,
    },
  },
  play: async ({ args, canvas, userEvent }) => {
    const menu = await rightClick(userEvent, canvas.getByRole("row", { name: "ci-publish" }));
    await expect(menuItemNames(menu)).toEqual([
      m.dataTableOpen(),
      m.dataTableOpenInNewTab(),
      text.remove,
    ]);
    await userEvent.keyboard("{Escape}");
    await waitForMenuToClose();

    // The menu selected ci-publish; backup-mirror joins it.
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "backup-mirror" })));
    await expect(canvas.getByText(selectedCount(2))).toBeVisible();
    await expect(
      canvas.queryByRole("button", { name: m.dataTableDelete() }),
    ).not.toBeInTheDocument();
    await userEvent.click(canvas.getByRole("button", { name: text.remove }));

    const dialog = await screen.findByRole("alertdialog", {
      name: "Remove 2 keys from the team?",
    });
    await expect(within(dialog).getByText(text.removeDescription)).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: text.remove }));

    await expect(args.onDelete).toHaveBeenCalledWith([keys[0], keys[2]]);
  },
});

// In German: the selection's texts are messages, the count's in its plural.
export const SelectionGerman = meta.story({
  args: selectable,
  globals: { locale: "de" },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "ci-publish" })));
    await expect(
      canvas.getByText(m.dataTableSelected({ count: 1 }, { locale: "de" })),
    ).toBeVisible();
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "deploy-staging" })));
    await expect(
      canvas.getByText(m.dataTableSelected({ count: 2 }, { locale: "de" })),
    ).toBeVisible();
    await expect(
      canvas.getByRole("button", { name: m.dataTableDelete({}, { locale: "de" }) }),
    ).toBeVisible();
  },
});

// In German: the toolbar's texts are messages.
export const German = meta.story({
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(
      canvas.getByRole("searchbox", { name: m.dataTableSearch({}, { locale: "de" }) }),
    ).toBeVisible();
    await expect(
      canvas.getByRole("button", { name: m.dataTableFilters({}, { locale: "de" }) }),
    ).toBeVisible();
    await expect(
      canvas.getByRole("button", { name: m.dataTableDisplay({}, { locale: "de" }) }),
    ).toBeVisible();
  },
});

// The keys by status, a status's group with its icon, and by owner, by the owners' names.
const groupingOptions: Array<DataTableGroupingOption> = [
  {
    id: "status",
    label: () => text.status,
    formatValue: (value) => statusBadges[value as Status].label,
    renderIcon: (value) => {
      const Icon = statusBadges[value as Status].icon;
      return <Icon aria-hidden />;
    },
  },
  { id: "owner", label: () => text.owner },
];

function treeGrid(canvas: { getByRole: typeof screen.getByRole }) {
  return canvas.getByRole("treegrid", { name: text.label });
}

// The groups' rows, the first level of the tree.
function groupRows(canvas: { getByRole: typeof screen.getByRole }) {
  return within(treeGrid(canvas))
    .getAllByRole("row")
    .filter((row) => row.getAttribute("aria-level") === "1");
}

function groupNames(canvas: { getByRole: typeof screen.getByRole }) {
  return groupRows(canvas).map((row) => row.getAttribute("aria-label"));
}

function groupRow(canvas: { getByRole: typeof screen.getByRole }, name: string) {
  return within(treeGrid(canvas)).getByRole("row", { name, expanded: true });
}

// Grouped by owner: a row for each owner, in the locale's order of their names, with the count of
// its keys, and its keys below it.
export const Grouped = meta.story({
  args: { groupingOptions, grouping: "owner" },
  play: async ({ canvas }) => {
    await expect(rowNames(treeGrid(canvas))).toEqual([
      "alice",
      "deploy-staging",
      "release-signing",
      "bob",
      "backup-mirror",
      "ci-bot",
      "ci-publish",
      "legacy-uploader",
    ]);
    const alice = groupRow(canvas, "alice");
    await expect(alice).toHaveAttribute("aria-expanded", "true");
    await expect(within(alice).getByText("2")).toBeVisible();
    await expect(canvas.getByRole("row", { name: "ci-publish" })).toHaveAttribute(
      "aria-level",
      "2",
    );
  },
});

// In groups, Right moves from a row to its chips too, and a chip's card opens.
export const PropertyPreviewInGroups = meta.story({
  args: { groupingOptions, grouping: "status" },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("searchbox", { name: m.dataTableSearch() }));
    await userEvent.tab();
    await userEvent.tab();
    await userEvent.tab();
    await userEvent.keyboard("{ArrowDown}");
    const row = canvas.getByRole("row", { name: "ci-publish" });
    await expect(row).toHaveFocus();

    await userEvent.keyboard("{ArrowRight}{ArrowRight}{ArrowRight}");
    await expect(within(row).getByRole("link", { name: `${text.owner}: ci-bot` })).toHaveFocus();
    await expect(
      await screen.findByRole("dialog", { name: text.owner }, { timeout: 2000 }),
    ).toHaveTextContent("CI Bot");
  },
});

// Group by in the Display popover groups the rows by a column, None ungroups them again.
export const GroupAndUngroup = meta.story({
  args: { groupingOptions },
  play: async ({ canvas, userEvent }) => {
    await expect(canvas.getByRole("grid", { name: text.label })).toBeVisible();

    await userEvent.click(canvas.getByRole("button", { name: m.dataTableDisplay() }));
    const dialog = await screen.findByRole("dialog", { name: m.dataTableDisplay() });
    const groupBy = within(dialog).getByRole("button", { name: new RegExp(m.dataTableGroupBy()) });
    await expect(groupBy).toHaveTextContent(m.dataTableGroupNone());
    await userEvent.click(groupBy);
    await userEvent.click(await screen.findByRole("option", { name: text.status }));

    // The statuses by their labels.
    await expect(groupNames(canvas)).toEqual([text.active, text.expired, text.revoked]);
    await expect(within(groupRow(canvas, text.active)).getByText("3")).toBeVisible();

    await userEvent.click(groupBy);
    await userEvent.click(await screen.findByRole("option", { name: m.dataTableGroupNone() }));

    await expect(rowNames(canvas.getByRole("grid", { name: text.label }))).toEqual(
      keys.map((key) => key.name),
    );
  },
});

// With onGroupingChange, the page controls the grouping: Group by reports the choice.
export const ControlledGrouping = meta.story({
  args: { groupingOptions, grouping: "owner", onGroupingChange: fn() },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: m.dataTableDisplay() }));
    const dialog = await screen.findByRole("dialog", { name: m.dataTableDisplay() });
    await userEvent.click(
      within(dialog).getByRole("button", { name: new RegExp(m.dataTableGroupBy()) }),
    );
    await userEvent.click(await screen.findByRole("option", { name: m.dataTableGroupNone() }));

    await expect(args.onGroupingChange).toHaveBeenCalledWith(undefined);
    await expect(groupRow(canvas, "alice")).toBeVisible();
  },
});

// A group's chevron collapses its rows, and expands them again.
export const CollapseWithPointer = meta.story({
  args: { groupingOptions, grouping: "status" },
  play: async ({ canvas, userEvent }) => {
    const active = groupRow(canvas, text.active);
    await userEvent.click(within(active).getByRole("button"));

    await expect(active).toHaveAttribute("aria-expanded", "false");
    await expect(canvas.queryByRole("row", { name: "ci-publish" })).not.toBeInTheDocument();
    // Another group's row stays. It may still fade in from the table's first render, which the click
    // can outpace: a busy browser may not have started the fade from opacity 0 yet.
    await waitFor(async () => {
      await expect(canvas.getByRole("row", { name: "backup-mirror" })).toBeVisible();
    });

    await userEvent.click(within(active).getByRole("button"));

    await expect(active).toHaveAttribute("aria-expanded", "true");
    // The group's rows fade in.
    await waitFor(async () => {
      await expect(canvas.getByRole("row", { name: "ci-publish" })).toBeVisible();
    });
  },
});

// The keyboard: Left collapses a group and Right expands it, Enter toggles it, Down skips the rows
// of a collapsed group, and Left on a row moves to its group.
export const CollapseWithKeyboard = meta.story({
  args: { groupingOptions, grouping: "status" },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("searchbox", { name: m.dataTableSearch() }));
    await userEvent.tab();
    await userEvent.tab();
    await userEvent.tab();
    const active = groupRow(canvas, text.active);
    await expect(active).toHaveFocus();

    await userEvent.keyboard("{ArrowLeft}");
    await expect(active).toHaveAttribute("aria-expanded", "false");
    await userEvent.keyboard("{ArrowDown}");
    await expect(groupRow(canvas, text.expired)).toHaveFocus();

    await userEvent.keyboard("{ArrowUp}{ArrowRight}");
    await expect(active).toHaveAttribute("aria-expanded", "true");
    await userEvent.keyboard("{ArrowDown}");
    await expect(canvas.getByRole("row", { name: "ci-publish" })).toHaveFocus();

    await userEvent.keyboard("{ArrowLeft}");
    await expect(active).toHaveFocus();

    await userEvent.keyboard("{Enter}");
    await expect(active).toHaveAttribute("aria-expanded", "false");
    await userEvent.keyboard("{Enter}");
    await expect(active).toHaveAttribute("aria-expanded", "true");
    await expect(navigate).not.toHaveBeenCalled();
  },
});

// The keyboard collapses the groups that show, and the groups that the search hides keep their
// state.
export const CollapseKeepsHiddenGroups = meta.story({
  args: { groupingOptions, grouping: "status" },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(within(groupRow(canvas, text.revoked)).getByRole("button"));
    const search = canvas.getByRole("searchbox", { name: m.dataTableSearch() });
    await userEvent.type(search, "ci-publish");
    await expect(groupNames(canvas)).toEqual([text.active]);

    await userEvent.tab();
    await userEvent.tab();
    await userEvent.tab();
    await expect(groupRow(canvas, text.active)).toHaveFocus();
    await userEvent.keyboard("{ArrowLeft}");
    await userEvent.clear(search);

    await expect(groupNames(canvas)).toEqual([text.active, text.expired, text.revoked]);
    const tree = within(treeGrid(canvas));
    await expect(tree.getByRole("row", { name: text.active })).toHaveAttribute(
      "aria-expanded",
      "false",
    );
    await expect(tree.getByRole("row", { name: text.expired })).toHaveAttribute(
      "aria-expanded",
      "true",
    );
    await expect(tree.getByRole("row", { name: text.revoked })).toHaveAttribute(
      "aria-expanded",
      "false",
    );
  },
});

// With onRowAction, Enter on a group still toggles it, and on a row opens the row.
export const GroupsWithRowAction = meta.story({
  args: { groupingOptions, grouping: "status", onRowAction: fn() },
  play: async ({ args, canvas, userEvent }) => {
    const expired = groupRow(canvas, text.expired);
    await userEvent.click(expired);
    await expect(expired).toHaveAttribute("aria-expanded", "false");
    await userEvent.keyboard("{Enter}");
    await expect(expired).toHaveAttribute("aria-expanded", "true");
    await expect(args.onRowAction).not.toHaveBeenCalled();

    await userEvent.keyboard("{ArrowDown}{Enter}");
    await expect(args.onRowAction).toHaveBeenCalledWith(keys[2]);
  },
});

// An option whose id names no column, as "owner.name" for the column that TanStack names
// "owner_name", isn't offered, and grouping by it leaves the rows as they are.
export const UnknownGroupingOption = meta.story({
  args: {
    groupingOptions: [...groupingOptions, { id: "owner.name", label: () => "Owner name" }],
    grouping: "owner.name",
  },
  play: async ({ canvas, userEvent }) => {
    await expect(rowNames(canvas.getByRole("grid", { name: text.label }))).toEqual(
      keys.map((key) => key.name),
    );

    await userEvent.click(canvas.getByRole("button", { name: m.dataTableDisplay() }));
    const dialog = await screen.findByRole("dialog", { name: m.dataTableDisplay() });
    const groupBy = within(dialog).getByRole("button", { name: new RegExp(m.dataTableGroupBy()) });
    await expect(groupBy).toHaveTextContent(m.dataTableGroupNone());
    await userEvent.click(groupBy);

    await expect(await screen.findByRole("option", { name: text.owner })).toBeInTheDocument();
    await expect(screen.queryByRole("option", { name: "Owner name" })).not.toBeInTheDocument();
    await userEvent.keyboard("{Escape}{Escape}");
  },
});

// Groups in the page's own order (compareValues): the statuses that need attention first.
export const CustomGroupOrder = meta.story({
  args: {
    grouping: "status",
    groupingOptions: groupingOptions.map((option) =>
      option.id === "status"
        ? {
            ...option,
            compareValues: (left: unknown, right: unknown) => {
              const rank: Record<string, number> = { revoked: 0, expired: 1, active: 2 };
              return (rank[String(left)] ?? 0) - (rank[String(right)] ?? 0);
            },
          }
        : option,
    ),
  },
  play: async ({ canvas }) => {
    await expect(groupNames(canvas)).toEqual([text.revoked, text.expired, text.active]);
  },
});

// Two owners of the same name: the owner column groups by the owner's id (getGroupingValue), so
// each keeps a group of its own.
const ownerNames: Record<string, string> = { u1: "alice", u2: "bob", u3: "ci-bot", u4: "alice" };
const ownerIds: Record<string, string> = { alice: "u1", bob: "u2", "ci-bot": "u3" };

export const SameLabelsApart = meta.story({
  args: {
    rows: [
      ...keys.map((key) => ({ ...key, ownerId: ownerIds[key.owner] })),
      {
        id: "k6",
        name: "docs-preview",
        status: "active",
        owner: "alice",
        ownerId: "u4",
        scopes: 1,
        created: "2026-11-21",
      },
    ],
    columns: columns.map((column) =>
      column.id === "owner" || ("accessorKey" in column && column.accessorKey === "owner")
        ? { ...column, getGroupingValue: (key: ApiKey) => key.ownerId }
        : column,
    ),
    groupingOptions: [
      { id: "owner", label: () => text.owner, formatValue: (id) => ownerNames[String(id)] ?? "" },
    ],
    grouping: "owner",
  },
  play: async ({ canvas }) => {
    const alices = groupRows(canvas).filter((row) => row.getAttribute("aria-label") === "alice");
    await expect(alices).toHaveLength(2);
    await expect(within(alices[0]).getByText("2")).toBeVisible();
    await expect(within(alices[1]).getByText("1")).toBeVisible();
  },
});

// Selection spans the groups: Shift+click selects across them, and Ctrl/Cmd+A selects the rows
// of a collapsed group too; the groups take no part in it.
export const SelectAcrossGroups = meta.story({
  args: { ...selectable, groupingOptions, grouping: "owner" },
  play: async ({ canvas, userEvent }) => {
    await expect(within(groupRow(canvas, "alice")).queryByRole("checkbox")).not.toBeInTheDocument();

    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "deploy-staging" })));
    await userEvent.keyboard("{Shift>}");
    await userEvent.click(canvas.getByRole("row", { name: "backup-mirror" }));
    await userEvent.keyboard("{/Shift}");
    await expect(canvas.getByText(selectedCount(3))).toBeVisible();

    // Enter toggles a group, which takes no part in the selection.
    const ciBot = groupRow(canvas, "ci-bot");
    await userEvent.click(within(ciBot).getByRole("button"));
    await expect(ciBot).toHaveAttribute("aria-expanded", "false");
    await expect(ciBot).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    await expect(ciBot).toHaveAttribute("aria-expanded", "true");
    await userEvent.keyboard("{Enter}");
    await expect(ciBot).toHaveAttribute("aria-expanded", "false");
    await expect(canvas.getByText(selectedCount(3))).toBeVisible();
    await userEvent.click(canvas.getByRole("row", { name: "deploy-staging" }));
    await userEvent.keyboard("{Control>}a{/Control}");
    await expect(canvas.getByText(selectedCount(keys.length))).toBeVisible();

    await userEvent.click(canvas.getByRole("button", { name: m.dataTableDelete() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.dataTableDeleteTitle({ count: keys.length }),
    });
    await userEvent.click(within(dialog).getByRole("button", { name: m.cancel() }));
    await waitFor(async () => {
      await expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    });
  },
});

// In German: Group by and its None are messages, and the groups are ordered in the locale's
// collation.
export const GroupedGerman = meta.story({
  args: { groupingOptions, grouping: "owner" },
  globals: { locale: "de" },
  play: async ({ canvas, userEvent }) => {
    await expect(groupRow(canvas, "alice")).toBeVisible();
    await userEvent.click(
      canvas.getByRole("button", { name: m.dataTableDisplay({}, { locale: "de" }) }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: m.dataTableDisplay({}, { locale: "de" }),
    });
    await userEvent.click(
      within(dialog).getByRole("button", {
        name: new RegExp(m.dataTableGroupBy({}, { locale: "de" })),
      }),
    );
    // The options' popover fades in.
    const none = await screen.findByRole("option", {
      name: m.dataTableGroupNone({}, { locale: "de" }),
    });
    await waitFor(async () => {
      await expect(none).toBeVisible();
    });
    await userEvent.keyboard("{Escape}");
  },
});

// Right-clicks a row and waits for its menu's first item to take the focus.
async function rightClick(
  userEvent: { pointer: (input: { keys: string; target: Element }) => Promise<void> },
  row: HTMLElement,
) {
  await userEvent.pointer({ keys: "[MouseRight]", target: row });
  const menu = await screen.findByRole("menu");
  await waitFor(async () => {
    await expect(within(menu).getAllByRole("menuitem")[0]).toHaveFocus();
  });
  return menu;
}

function menuItemNames(menu: HTMLElement) {
  return within(menu)
    .getAllByRole("menuitem")
    .map((item) => item.textContent);
}

async function waitForMenuToClose() {
  await waitFor(async () => {
    await expect(screen.queryByRole("menu")).not.toBeInTheDocument();
  });
}

// A right-click on a row that isn't selected selects it alone, and its menu acts on it: Open, Open
// in new tab, the bulk actions that apply to it, and Delete last. The focus returns to the row.
export const ContextMenuOnRow = meta.story({
  args: selectable,
  beforeEach: () => {
    revoke.mockClear();
  },
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "ci-publish" })));
    const row = canvas.getByRole("row", { name: "deploy-staging" });

    const menu = await rightClick(userEvent, row);

    await expect(menu).toHaveAccessibleName(m.dataTableRowActions({ name: "deploy-staging" }));
    await expect(menuItemNames(menu)).toEqual([
      m.dataTableOpen(),
      m.dataTableOpenInNewTab(),
      text.revoke,
      m.dataTableDelete(),
    ]);
    await expect(canvas.getByText(selectedCount(1))).toBeVisible();
    await expect(row).toHaveAttribute("aria-selected", "true");
    await expect(canvas.getByRole("row", { name: "ci-publish" })).toHaveAttribute(
      "aria-selected",
      "false",
    );
    // A new tab is the browser's: the item is a link to the row's route.
    const newTab = within(menu).getByRole("menuitem", { name: m.dataTableOpenInNewTab() });
    await expect(newTab).toHaveAttribute("href", "/keys/k2");
    await expect(newTab).toHaveAttribute("target", "_blank");

    await userEvent.click(within(menu).getByRole("menuitem", { name: text.revoke }));

    await expect(revoke).toHaveBeenCalledWith([keys[1]]);
    await waitForMenuToClose();
    await waitFor(async () => {
      await expect(row).toHaveFocus();
    });
  },
});

// A right-click on a selected row acts on the whole selection: the menu's header names the count,
// it has no Open, a bulk action gets the rows it applies to, and Delete asks about them all.
export const ContextMenuOnSelection = meta.story({
  args: selectable,
  beforeEach: () => {
    revoke.mockClear();
  },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "ci-publish" })));
    await userEvent.click(selectionBox(canvas.getByRole("row", { name: "backup-mirror" })));

    const menu = await rightClick(userEvent, canvas.getByRole("row", { name: "backup-mirror" }));

    await expect(menu).toHaveAccessibleName(selectedCount(2));
    // Once the menu has entered with its animation.
    await waitFor(async () => {
      await expect(within(menu).getByText(selectedCount(2))).toBeVisible();
    });
    await expect(menuItemNames(menu)).toEqual([text.revoke, m.dataTableDelete()]);
    await expect(canvas.getByText(selectedCount(2))).toBeVisible();

    await userEvent.click(within(menu).getByRole("menuitem", { name: m.dataTableDelete() }));
    const dialog = await screen.findByRole("alertdialog", {
      name: m.dataTableDeleteTitle({ count: 2 }),
    });
    await userEvent.click(within(dialog).getByRole("button", { name: m.dataTableDelete() }));

    await expect(args.onDelete).toHaveBeenCalledWith([keys[0], keys[2]]);
    await expect(revoke).not.toHaveBeenCalled();
    await waitFor(async () => {
      await expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    });
  },
});

// Shift+F10 opens the focused row's menu below it; Open follows the row's link. The context-menu
// key opens it as well, and Escape closes it, giving the row its focus back.
export const ContextMenuWithKeyboard = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("searchbox", { name: m.dataTableSearch() }));
    await userEvent.tab();
    await userEvent.tab();
    await userEvent.tab();
    await userEvent.keyboard("{ArrowDown}");
    const row = canvas.getByRole("row", { name: "deploy-staging" });
    await expect(row).toHaveFocus();

    await userEvent.keyboard("{ContextMenu}");
    const menu = await screen.findByRole("menu", {
      name: m.dataTableRowActions({ name: "deploy-staging" }),
    });
    await waitFor(async () => {
      await expect(within(menu).getByRole("menuitem", { name: m.dataTableOpen() })).toHaveFocus();
    });
    await expect(menu.getBoundingClientRect().top).toBeGreaterThanOrEqual(
      row.getBoundingClientRect().bottom,
    );
    await userEvent.keyboard("{Escape}");
    await waitForMenuToClose();
    await waitFor(async () => {
      await expect(row).toHaveFocus();
    });

    await userEvent.keyboard("{Shift>}{F10}{/Shift}");
    await waitFor(async () => {
      await expect(screen.getByRole("menuitem", { name: m.dataTableOpen() })).toHaveFocus();
    });
    await userEvent.keyboard("{Enter}");

    await expect(navigate).toHaveBeenCalledWith("/keys/k2", undefined);
    await waitForMenuToClose();
  },
});

// With onRowAction, Open opens the row as a click does.
export const ContextMenuOpensRow = meta.story({
  args: { onRowAction: fn() },
  play: async ({ args, canvas, userEvent }) => {
    const menu = await rightClick(userEvent, canvas.getByRole("row", { name: "backup-mirror" }));
    await expect(menuItemNames(menu)).toEqual([m.dataTableOpen(), m.dataTableOpenInNewTab()]);

    await userEvent.click(within(menu).getByRole("menuitem", { name: m.dataTableOpen() }));

    await expect(args.onRowAction).toHaveBeenCalledWith(keys[2]);
    await expect(navigate).not.toHaveBeenCalled();
    await waitForMenuToClose();
  },
});

// With nothing to open and no actions, a right-click leaves the browser its own menu.
export const NoContextMenu = meta.story({
  args: { getRowHref: undefined },
  play: async ({ canvas }) => {
    const notCancelled = fireEvent.contextMenu(canvas.getByRole("row", { name: "ci-publish" }));

    await expect(notCancelled).toBe(true);
    await expect(screen.queryByRole("menu")).not.toBeInTheDocument();
  },
});

// In groups, a row has its menu as well; a group has none.
export const ContextMenuInGroups = meta.story({
  args: { ...selectable, groupingOptions, grouping: "owner" },
  play: async ({ canvas, userEvent }) => {
    await expect(fireEvent.contextMenu(groupRow(canvas, "alice"))).toBe(true);
    await expect(screen.queryByRole("menu")).not.toBeInTheDocument();

    const row = canvas.getByRole("row", { name: "release-signing" });
    const menu = await rightClick(userEvent, row);

    await expect(menu).toHaveAccessibleName(m.dataTableRowActions({ name: "release-signing" }));
    await expect(row).toHaveAttribute("aria-selected", "true");
    await userEvent.keyboard("{Escape}");
    await waitForMenuToClose();
    await waitFor(async () => {
      await expect(row).toHaveFocus();
    });
  },
});

// In German: the menu's items and name are messages.
export const ContextMenuGerman = meta.story({
  args: selectable,
  globals: { locale: "de" },
  play: async ({ canvas, userEvent }) => {
    const menu = await rightClick(userEvent, canvas.getByRole("row", { name: "ci-publish" }));

    await expect(menu).toHaveAccessibleName(
      m.dataTableRowActions({ name: "ci-publish" }, { locale: "de" }),
    );
    await expect(menuItemNames(menu)).toEqual([
      m.dataTableOpen({}, { locale: "de" }),
      m.dataTableOpenInNewTab({}, { locale: "de" }),
      text.revoke,
      m.dataTableDelete({}, { locale: "de" }),
    ]);
    await userEvent.keyboard("{Escape}");
    await waitForMenuToClose();
  },
});

// A row whose property has no value, as a field that the API leaves out, shows no chip for it.
export const MissingProperty = meta.story({
  args: {
    rows: [{ id: "k0", name: "no-created", status: "active", owner: "alice", scopes: 1 }, ...keys],
  },
  play: async ({ canvas }) => {
    const row = canvas.getByRole("row", { name: "no-created" });
    await expect(within(row).queryByText(`${text.created}:`)).not.toBeInTheDocument();
    await expect(within(row).getByText(`${text.owner}:`)).toBeInTheDocument();
  },
});
