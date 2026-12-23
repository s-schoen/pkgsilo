import { delay, http, HttpResponse } from "msw";
import { expect, waitFor } from "storybook/test";

import preview from "#.storybook/preview";
import { getGetPackageDependenciesMockHandler } from "@/api/gen/client/packages/packages.msw.ts";
import { PackageDependencies } from "@/features/packages/components/package-dependencies.tsx";
import { m } from "@/paraglide/messages.js";

const path = "/api/v1/repositories/:id/packages/:packageId/dependencies";

const manyProvided = Array.from({ length: 11 }, (_, index) => `libhello.so.${index}()(64bit)`);

const meta = preview.meta({
  component: PackageDependencies,
  args: {
    repositoryId: "00000000-0000-4000-8000-000000000401",
    packageId: "00000000-0000-4000-8000-000000000501",
  },
});

// A deb's dependencies, one list per kind, in the API's order.
export const Deb = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      getGetPackageDependenciesMockHandler({
        data: {
          dependencies: [
            { kind: "preDepends", items: ["dpkg (>= 1.19.0)"] },
            { kind: "depends", items: ["libc6 (>= 2.34)", "default-mta | mail-transport-agent"] },
            { kind: "breaks", items: ["hello-traditional (<< 2.9)"] },
            { kind: "provides", items: ["greeter (= 2.10)"] },
          ],
        },
      }),
    );
  },
  play: async ({ canvas }) => {
    const depends = await canvas.findByRole("list", { name: m.packageDependenciesDepends() });
    await expect([...depends.children].map((item) => item.textContent)).toEqual([
      "libc6 (>= 2.34)",
      "default-mta | mail-transport-agent",
    ]);
    await expect(
      canvas.getAllByRole("heading", { level: 3 }).map((heading) => heading.textContent),
    ).toEqual([
      m.packageDependenciesPreDepends(),
      m.packageDependenciesDepends(),
      m.packageDependenciesBreaks(),
      m.packageDependenciesProvides(),
    ]);
    await expect(canvas.queryByRole("button")).not.toBeInTheDocument();
  },
});

// An rpm that provides more than shows at once: that list starts collapsed, and the others don't.
export const LongList = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      getGetPackageDependenciesMockHandler({
        data: {
          dependencies: [
            { kind: "requires", items: ["/usr/bin/bash", "openssl-libs >= 1:3.0.7"] },
            { kind: "provides", items: manyProvided },
          ],
        },
      }),
    );
  },
  play: async ({ canvas, userEvent }) => {
    await expect(await canvas.findByText("openssl-libs >= 1:3.0.7")).toBeVisible();
    const trigger = canvas.getByRole("button", {
      name: m.packageDependenciesCount({ count: manyProvided.length }),
    });
    await expect(canvas.getByText(manyProvided[0])).not.toBeVisible();

    await userEvent.click(trigger);
    await waitFor(async () => {
      await expect(canvas.getByText(manyProvided[10])).toBeVisible();
    });
  },
});

// A package that states none says so.
export const Empty = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(getGetPackageDependenciesMockHandler({ data: { dependencies: [] } }));
  },
  play: async ({ canvas }) => {
    await expect(await canvas.findByText(m.packageDependenciesEmpty())).toBeVisible();
  },
});

// Until the API has answered, a spinner shows.
export const Loading = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(http.get(path, async () => delay("infinite")));
  },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("progressbar", { name: m.loading() })).toBeInTheDocument();
  },
});

// A failure says so, and the button loads them again.
export const Failed = meta.story({
  beforeEach: ({ msw }) => {
    msw.use(
      http.get(path, () => HttpResponse.json({}, { status: 500 }), { once: true }),
      getGetPackageDependenciesMockHandler({
        data: { dependencies: [{ kind: "depends", items: ["libc6 (>= 2.34)"] }] },
      }),
    );
  },
  play: async ({ canvas, userEvent }) => {
    await expect(await canvas.findByRole("alert")).toHaveTextContent(m.packageDependenciesFailed());

    await userEvent.click(canvas.getByRole("button", { name: m.tryAgain() }));
    await expect(await canvas.findByText("libc6 (>= 2.34)")).toBeVisible();
    await expect(canvas.queryByRole("alert")).not.toBeInTheDocument();
  },
});

// The messages in German; the kinds keep the format's names.
export const German = meta.story({
  globals: { locale: "de" },
  beforeEach: ({ msw }) => {
    msw.use(
      getGetPackageDependenciesMockHandler({
        data: {
          dependencies: [
            { kind: "requires", items: ["/usr/bin/bash"] },
            { kind: "provides", items: manyProvided },
          ],
        },
      }),
    );
  },
  play: async ({ canvas }) => {
    await expect(
      await canvas.findByRole("button", {
        name: m.packageDependenciesCount({ count: manyProvided.length }, { locale: "de" }),
      }),
    ).toBeVisible();
    await expect(canvas.getByRole("list", { name: "Requires" })).toBeVisible();
  },
});
