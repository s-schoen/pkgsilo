import type { RepositoryResponse } from "@/api/gen/client/model/repositoryResponse.ts";

// The name a repository shows by: its name, else its id, since the actor may be denied the name.
export function repositoryName(repository: RepositoryResponse): string {
  return repository.name ?? repository.id;
}
