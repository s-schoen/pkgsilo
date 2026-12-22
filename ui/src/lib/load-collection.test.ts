import { queryCollectionOptions } from "@tanstack/query-db-collection";
import { collectionOptions } from "@tanstack/react-db";
import { describe, expect, it, vi } from "vitest";

import { loadCollection, loadOptionalCollection } from "@/lib/load-collection.ts";
import { createTestClients } from "@/test/clients.ts";

type Thing = { id: string };

type Clients = ReturnType<typeof createTestClients>;

const queryKey = ["things"];
const thing: Thing = { id: "1" };
const failure = new Error("the request failed");

// Clients that retry an error, after a second at the earliest, as the app's do.
function retryingClients() {
  const clients = createTestClients();
  clients.queryClient.setDefaultOptions({ queries: { retry: 3 } });
  return clients;
}

// A collection of these clients over this request.
function things({ queryClient, dbClient }: Clients, queryFn: () => Promise<Array<Thing>>) {
  return dbClient.collection(
    collectionOptions("things", () =>
      queryCollectionOptions({
        id: "things",
        queryClient,
        queryKey,
        queryFn,
        getKey: ({ id }) => id,
      }),
    ),
  );
}

function collection(status: string) {
  return {
    status,
    preload: vi.fn<() => Promise<void>>().mockResolvedValue(),
    reload: vi.fn<() => Promise<void>>().mockResolvedValue(),
  };
}

describe("loadCollection", () => {
  it.each(["idle", "loading", "ready", "cleaned-up"])(
    "preloads a collection that is %s",
    async (status) => {
      const target = collection(status);

      await loadCollection(target);

      expect(target.preload).toHaveBeenCalledOnce();
      expect(target.reload).not.toHaveBeenCalled();
    },
  );

  it("loads a collection again that failed to load", async () => {
    const target = collection("error");

    await loadCollection(target);

    expect(target.reload).toHaveBeenCalledOnce();
    expect(target.preload).not.toHaveBeenCalled();
  });

  it("rejects when the load fails", async () => {
    const target = collection("error");
    target.reload.mockRejectedValue(new Error("The API failed."));

    await expect(loadCollection(target)).rejects.toThrow("The API failed.");
  });

  it("loads a collection that failed before", async () => {
    const request = vi.fn<() => Promise<Array<Thing>>>().mockRejectedValueOnce(failure);
    request.mockResolvedValue([thing]);
    const target = things(createTestClients(), request);

    await expect(loadCollection(target)).rejects.toThrow(failure.message);
    await loadCollection(target);

    expect(target.toArray).toMatchObject([thing]);
  });
});

describe("loadOptionalCollection", () => {
  it("waits for the collection", async () => {
    const clients = retryingClients();
    const target = things(clients, async () => Promise.resolve([thing]));

    await loadOptionalCollection(clients.queryClient, queryKey, target);

    expect(target.toArray).toMatchObject([thing]);
  });

  it("resolves when the collection fails", async () => {
    const clients = createTestClients();
    const target = things(clients, async () => Promise.reject(failure));

    await loadOptionalCollection(clients.queryClient, queryKey, target);

    expect(target.status).toBe("error");
  });

  it("doesn't wait for the retries, not even for those of an earlier load", async () => {
    const request = vi.fn<() => Promise<Array<Thing>>>().mockRejectedValue(failure);
    const clients = retryingClients();
    const target = things(clients, request);

    await loadOptionalCollection(clients.queryClient, queryKey, target);
    await loadOptionalCollection(clients.queryClient, queryKey, target);

    expect(request).toHaveBeenCalledOnce();
    expect(target.status).toBe("loading");
    // The retries end with the test.
    await clients.queryClient.cancelQueries();
  });
});
