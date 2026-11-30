import { createFileRoute } from "@tanstack/react-router";

import { NotFound } from "@/components/errors/not-found.tsx";

// A group's page, which the list's rows link to.
// TODO(groups-ui 04): the details page.
export const Route = createFileRoute("/_authenticated/groups/$id")({
  component: NotFound,
});
