import { getDownloadPackageUrl } from "@/api/gen/client/packages/packages.ts";

import type { LinkProps } from "react-aria-components/Link";

// A React Aria link's href, which the RouterConfig types as a route of the app.
type Href = NonNullable<LinkProps["href"]>;

// The href of a package's file (GET /api/v1/repositories/{id}/packages/{packageId}/file), for a
// link with download, which the browser follows itself instead of the router. It's no route of the
// app, so it's cast to the routes' type.
export function packageFileHref(repositoryId: string, packageId: string): Href {
  return getDownloadPackageUrl(repositoryId, packageId) as Href;
}

// The href of a package's homepage, an address that its file states, for a link that leaves the
// app: an http or https URL only, so that a package can't make a link run a script (javascript:)
// or open anything else; undefined for any other value, which the page then shows as text. It's
// no route of the app, so it's cast to the routes' type.
export function homepageHref(homepage: string): Href | undefined {
  let url: URL;
  try {
    url = new URL(homepage);
  } catch {
    return undefined;
  }
  return url.protocol === "http:" || url.protocol === "https:" ? (url.href as Href) : undefined;
}
