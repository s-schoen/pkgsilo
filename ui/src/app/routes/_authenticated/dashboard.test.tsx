import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import { createClients } from "@/app/clients.ts";
import { m } from "@/paraglide/messages.js";
import { dashboard } from "@/test/dashboard.ts";
import { renderRoute } from "@/test/render-route.tsx";
import { server } from "@/test/server.ts";
import { permissions, signedIn, testIdentity } from "@/test/session.ts";

import type { PackageOverviewResponse } from "@/api/gen/client/model/packageOverviewResponse.ts";
import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

const internal: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000401",
  name: "internal",
  format: "deb",
};
const el9: RepositoryResponse = {
  id: "00000000-0000-4000-8000-000000000402",
  name: "el9",
  format: "rpm",
};
const repositories = [internal, el9];

const overview: PackageOverviewResponse = {
  repositories: [
    { repositoryId: internal.id, packages: 1200, size: 1_500_000, unpublished: 0 },
    { repositoryId: el9.id, packages: 34, size: 500_000, unpublished: 0 },
  ],
  uploads: [{ date: new Date().toISOString().slice(0, 10), packages: 7 }],
  latest: [
    {
      id: "00000000-0000-4000-8000-000000000501",
      repositoryId: internal.id,
      name: "hello",
      version: "2.10-3",
      architecture: "amd64",
      createdBy: testIdentity.id,
      createdAt: "2026-12-20T10:00:00Z",
    },
  ],
};

// The handler of a request that fails with a server error.
function failing(path: string) {
  return http.get(path, () =>
    HttpResponse.json(
      { type: "about:blank", title: "Internal Server Error", status: 500 },
      { status: 500, headers: { "Content-Type": "application/problem+json" } },
    ),
  );
}

function findTitle() {
  return screen.findByRole("heading", { level: 1, name: m.dashboard() });
}

// The tile with this label, if it shows: the group of its name and its values.
function queryTile(label: string) {
  const term = screen.queryAllByRole("term").find(({ textContent }) => textContent === label);
  return term?.parentElement ?? null;
}

function newRepositoryButton() {
  return screen.queryByRole("button", { name: m.repositoryNew() });
}

function queryLatestUploads() {
  return screen.queryByRole("region", { name: m.dashboardLatestUploads() });
}

function queryRepositoryChart() {
  return screen.queryByRole("region", { name: m.dashboardByRepository() });
}

function queryAttention() {
  return screen.queryByRole("region", { name: m.dashboardAttention() });
}

function queryUploadsChart() {
  return screen.queryByRole("region", { name: m.dashboardUploads() });
}

describe("dashboard", () => {
  it("shows an administrator the repositories, the packages and their size", async () => {
    server.use(...signedIn(), ...dashboard({ repositories, overview }));
    renderRoute("/");

    expect(await findTitle()).toBeInTheDocument();
    expect(queryTile(m.repositories())).toHaveTextContent("2");
    expect(queryTile(m.repositories())).toHaveTextContent("1 deb · 1 rpm");
    expect(queryTile(m.packages())).toHaveTextContent("1,234");
    expect(queryTile(m.dashboardStorage())).toHaveTextContent("2 MB");
    expect(queryUploadsChart()).toBeInTheDocument();
    expect(newRepositoryButton()).not.toBeInTheDocument();
  });

  it("leaves out the packages without package:read", async () => {
    server.use(...signedIn(), ...dashboard({ repositories, overview }));
    server.use(permissions(["repository:read"]));
    renderRoute("/");

    await findTitle();
    expect(queryTile(m.repositories())).toBeInTheDocument();
    expect(queryTile(m.packages())).not.toBeInTheDocument();
    expect(queryTile(m.dashboardStorage())).not.toBeInTheDocument();
    expect(queryLatestUploads()).not.toBeInTheDocument();
    expect(queryRepositoryChart()).not.toBeInTheDocument();
    expect(queryUploadsChart()).not.toBeInTheDocument();
  });

  it("opens a repository from the chart", async () => {
    const user = userEvent.setup();
    const pagination = { offset: 0, limit: 100, nextOffset: null };
    server.use(
      ...signedIn(),
      ...dashboard({ repositories, overview }),
      http.get("/api/v1/repositories/:id/packages", () =>
        HttpResponse.json({ data: [], pagination }),
      ),
      http.get("/api/v1/repositories/:id/distributions", () =>
        HttpResponse.json({ data: [], pagination }),
      ),
    );
    const { router } = renderRoute("/");

    await findTitle();
    const chart = screen.getByRole("img", { name: m.dashboardByRepository() });
    // The keyboard reaches the chart after the switch before it.
    await user.click(screen.getByRole("radio", { name: m.dashboardCount() }));
    await user.tab();
    expect(chart).toHaveFocus();
    await user.keyboard("{Enter}");

    expect(await screen.findByRole("heading", { level: 1, name: "internal" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/repositories/${internal.id}`);
  });

  it("opens a package from the latest uploads", async () => {
    const user = userEvent.setup();
    const [hello] = overview.latest ?? [];
    const pagination = { offset: 0, limit: 100, nextOffset: null };
    server.use(
      ...signedIn(),
      ...dashboard({ repositories, overview }),
      http.get("/api/v1/repositories/:id/packages", () =>
        HttpResponse.json({ data: [hello], pagination }),
      ),
      http.get("/api/v1/repositories/:id/distributions", () =>
        HttpResponse.json({ data: [], pagination }),
      ),
    );
    const { router } = renderRoute("/");

    await findTitle();
    expect(queryLatestUploads()).toHaveTextContent("internal");
    expect(queryLatestUploads()).toHaveTextContent("Ada Lovelace");
    await user.click(screen.getByRole("link", { name: "hello 2.10-3" }));

    expect(
      await screen.findByRole("heading", { level: 1, name: "hello 2.10-3" }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(
      `/repositories/${internal.id}/packages/${hello.id}`,
    );
  });

  it("hides the latest uploads without packages", async () => {
    server.use(
      ...signedIn(),
      ...dashboard({ repositories, overview: { ...overview, latest: [] } }),
    );
    renderRoute("/");

    await findTitle();
    expect(queryTile(m.packages())).toBeInTheDocument();
    expect(queryLatestUploads()).not.toBeInTheDocument();
  });

  it("opens the unpublished packages of a repository from what needs attention", async () => {
    const user = userEvent.setup();
    const pagination = { offset: 0, limit: 100, nextOffset: null };
    server.use(
      ...signedIn(),
      ...dashboard({
        repositories,
        overview: {
          ...overview,
          repositories: [{ repositoryId: internal.id, packages: 2, unpublished: 1 }],
        },
      }),
      http.get("/api/v1/repositories/:id/packages", () =>
        HttpResponse.json({
          data: [
            { id: "p1", name: "hello", version: "2.10-3", distributions: ["trixie"] },
            { id: "p2", name: "hello", version: "2.12-1", distributions: [] },
          ],
          pagination,
        }),
      ),
      http.get("/api/v1/repositories/:id/distributions", () =>
        HttpResponse.json({ data: [], pagination }),
      ),
    );
    const { router } = renderRoute("/");

    await findTitle();
    await user.click(
      screen.getByRole("button", { name: m.dashboardUnpublishedPackages({ count: 1 }) }),
    );
    await user.click(screen.getByRole("link", { name: "internal" }));

    expect(await screen.findByText("2.12-1")).toBeInTheDocument();
    expect(screen.queryByText("2.10-3")).not.toBeInTheDocument();
    expect(router.state.location.pathname).toBe(`/repositories/${internal.id}`);
    expect(router.state.location.search).toEqual({ tab: "packages", publication: "unpublished" });
  });

  it("names an expired signing key, even when the package overview fails to load", async () => {
    server.use(
      http.get("/api/v1/packages/overview", () => new HttpResponse(null, { status: 500 })),
      ...signedIn(),
      ...dashboard({
        repositories: [{ ...internal, signingKeyId: "k1" }],
        signingKeys: [{ id: "k1", name: "release", expiresAt: "2026-01-01T12:00:00Z" }],
      }),
    );
    renderRoute("/");

    await findTitle();
    expect(queryAttention()).toHaveTextContent(
      m.dashboardKeyExpired({ name: "release", date: "Jan 1, 2026" }),
    );
  });

  it("hides what needs attention when nothing does", async () => {
    server.use(...signedIn(), ...dashboard({ repositories, overview }));
    renderRoute("/");

    await findTitle();
    expect(queryAttention()).not.toBeInTheDocument();
  });

  it("welcomes an identity without permissions", async () => {
    server.use(...signedIn(), ...dashboard());
    server.use(permissions([]));
    renderRoute("/");

    await findTitle();
    expect(screen.getByText(m.welcome())).toBeInTheDocument();
    expect(screen.queryByText(m.repositoriesEmpty())).not.toBeInTheDocument();
    expect(screen.queryAllByRole("term")).toEqual([]);
  });

  it("welcomes in German when the browser prefers it", async () => {
    vi.spyOn(navigator, "languages", "get").mockReturnValue(["de-DE", "en"]);
    server.use(...signedIn(), ...dashboard());
    server.use(permissions([]));
    renderRoute("/");

    expect(await screen.findByText(m.welcome({}, { locale: "de" }))).toBeInTheDocument();
  });

  it("leads from an empty installation to a new repository", async () => {
    const user = userEvent.setup();
    server.use(...signedIn(), ...dashboard());
    const { router } = renderRoute("/");

    await findTitle();
    expect(screen.getByText(m.repositoriesEmpty())).toBeInTheDocument();
    expect(screen.queryAllByRole("term")).toEqual([]);
    await user.click(screen.getByRole("button", { name: m.repositoryNew() }));

    await waitFor(() => {
      expect(router.state.location.pathname).toBe("/repositories/new");
    });
  });

  it("offers no new repository without the permission to create one", async () => {
    server.use(...signedIn(), ...dashboard());
    server.use(permissions(["repository:read", "package:read"]));
    renderRoute("/");

    await findTitle();
    expect(screen.getByText(m.repositoriesEmpty())).toBeInTheDocument();
    expect(newRepositoryButton()).not.toBeInTheDocument();
  });

  it("shows the repositories when the package overview fails to load", async () => {
    server.use(failing("/api/v1/packages/overview"), ...signedIn(), ...dashboard({ repositories }));
    renderRoute("/");

    await findTitle();
    expect(queryTile(m.repositories())).toHaveTextContent("2");
    expect(queryTile(m.packages())).not.toBeInTheDocument();
    expect(queryRepositoryChart()).not.toBeInTheDocument();
    expect(queryUploadsChart()).not.toBeInTheDocument();
  });

  it("says that the signing keys are missing when they fail to load", async () => {
    server.use(
      failing("/api/v1/signing-keys"),
      ...signedIn(),
      ...dashboard({ repositories: [{ ...internal, signingKeyId: "k1" }], overview }),
    );
    // The app's own clients, which retry an error three times, over 7 seconds: longer than
    // findBy waits.
    const clients = createClients();
    renderRoute("/", clients);

    await findTitle();
    expect(queryAttention()).toHaveTextContent(m.dashboardKeysMissing());
    expect(queryTile(m.repositories())).toHaveTextContent("1");
    expect(queryLatestUploads()).toBeInTheDocument();
    // The page's own retries end with the test.
    await clients.queryClient.cancelQueries();
  });

  it("loads the signing keys that failed to load when it opens again", async () => {
    const user = userEvent.setup();
    server.use(
      failing("/api/v1/signing-keys"),
      ...signedIn(),
      ...dashboard({ repositories: [{ ...internal, signingKeyId: "k1" }] }),
    );
    renderRoute("/");

    await findTitle();
    expect(queryAttention()).toHaveTextContent(m.dashboardKeysMissing());

    server.use(
      ...dashboard({
        repositories: [{ ...internal, signingKeyId: "k1" }],
        signingKeys: [{ id: "k1", name: "release", expiresAt: "2026-01-01T12:00:00Z" }],
      }),
    );
    await user.click(screen.getByRole("link", { name: m.repositories() }));
    await screen.findByRole("heading", { level: 1, name: m.repositories() });
    await user.click(screen.getByRole("link", { name: m.dashboard() }));

    await findTitle();
    expect(queryAttention()).toHaveTextContent(
      m.dashboardKeyExpired({ name: "release", date: "Jan 1, 2026" }),
    );
    expect(queryAttention()).not.toHaveTextContent(m.dashboardKeysMissing());
  });

  it("leaves out who uploaded a package when the identities fail to load", async () => {
    server.use(
      failing("/api/v1/identities"),
      ...signedIn(),
      ...dashboard({ repositories, overview }),
    );
    // As above, the app's own clients, whose retries take longer than findBy waits.
    const clients = createClients();
    renderRoute("/", clients);

    await findTitle();
    expect(queryLatestUploads()).toHaveTextContent("hello 2.10-3");
    expect(queryLatestUploads()).not.toHaveTextContent(m.identityUnknown());
    expect(queryTile(m.repositories())).toHaveTextContent("2");
    await clients.queryClient.cancelQueries();
  });

  it("offers to load the page again when the repositories fail to load", async () => {
    const user = userEvent.setup();
    server.use(
      failing("/api/v1/repositories"),
      ...signedIn(),
      ...dashboard({ repositories, overview }),
    );
    renderRoute("/");

    expect(await screen.findByRole("alert")).toHaveTextContent(m.dashboardFailed());
    expect(await findTitle()).toBeInTheDocument();
    // The app's frame stays, whose navigation leads to the other pages.
    expect(screen.getByRole("link", { name: m.repositories() })).toBeInTheDocument();
    expect(screen.queryByText(m.repositoriesEmpty())).not.toBeInTheDocument();

    // It fails again, and the page still offers it.
    let requests = 0;
    server.use(
      http.get("/api/v1/repositories", () => {
        requests += 1;
        return new HttpResponse(null, { status: 500 });
      }),
    );
    await user.click(screen.getByRole("button", { name: m.tryAgain() }));
    await waitFor(() => {
      expect(requests).toBe(1);
    });
    expect(await screen.findByRole("button", { name: m.tryAgain() })).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(m.dashboardFailed());

    server.use(...dashboard({ repositories, overview }));
    await user.click(screen.getByRole("button", { name: m.tryAgain() }));

    await waitFor(() => {
      expect(queryTile(m.repositories())).toHaveTextContent("2");
    });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});
