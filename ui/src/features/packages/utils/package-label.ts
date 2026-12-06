import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";

// What names a package to the user, such as in a toast: its name and version, as "hello 1.0-1",
// since a repository holds several versions of a name; what the actor may read of them, or its id
// without either.
export function packageLabel(pkg: PackageResponse): string {
  const label = [pkg.name, pkg.version].filter((part) => part !== undefined).join(" ");
  return label === "" ? pkg.id : label;
}
