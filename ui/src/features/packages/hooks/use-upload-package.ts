import { useQueryClient } from "@tanstack/react-query";
import { useCallback } from "react";

import { useUploadPackage as useUploadPackageMutation } from "@/api/gen/client/packages/packages.ts";
import { getListRepositoryDistributionsQueryKey } from "@/api/gen/client/repositories/repositories.ts";
import { showToast } from "@/components/ui/toast";
import { apiProblem } from "@/features/identities/utils/api-problem.ts";
import { invalidatePackageLists } from "@/features/packages/api/repository-packages-collection.ts";
import { packageLabel } from "@/features/packages/utils/package-label.ts";
import {
  invalidPackageReason,
  isPackageExists,
  isPackageTooLarge,
  versionTooOldMessage,
} from "@/features/packages/utils/package-problem.ts";
import { isDistributionNotFound } from "@/features/repositories/utils/api-problem.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

// The outcome of an upload: uploaded, which a toast has said; a failure for the dialog to show,
// on the field it concerns (the file or the distributions) or, without one, above the fields; or
// nothing to show, as for a 401, which leads to the sign-in page (redirectOnUnauthorized).
export type UploadPackageResult =
  | { status: "uploaded" }
  | { status: "rejected"; field?: "file" | "distributions"; message: string }
  | { status: "failed" };

// The distributions' names as a list of the locale, as "stable and testing".
function listOf(names: ReadonlyArray<string>): string {
  return new Intl.ListFormat(getLocale(), { type: "conjunction" }).format(names);
}

// What the dialog says about a failed upload.
function rejection(error: unknown): UploadPackageResult {
  if (isPackageExists(error)) {
    return { status: "rejected", field: "file", message: m.packageUploadExists() };
  }
  if (isPackageTooLarge(error)) {
    return { status: "rejected", field: "file", message: m.packageUploadTooLarge() };
  }
  const reason = invalidPackageReason(error);
  if (reason !== undefined) {
    return { status: "rejected", field: "file", message: m.packageUploadInvalid({ reason }) };
  }
  if (isDistributionNotFound(error)) {
    return {
      status: "rejected",
      field: "distributions",
      message: m.packageUploadDistributionMissing(),
    };
  }
  const tooOld = versionTooOldMessage(error);
  if (tooOld !== undefined) {
    return { status: "rejected", field: "distributions", message: tooOld };
  }
  const { status } = apiProblem(error);
  if (status === 401) {
    return { status: "failed" };
  }
  return {
    status: "rejected",
    message: status === 403 ? m.packageUploadForbidden() : m.packageUploadFailed(),
  };
}

// Uploads a package file into the repository repositoryId (POST /repositories/{id}/packages), as
// the raw body with Content-Type application/octet-stream, publishing it into each distribution
// named, for the upload dialog: upload resolves once the API has answered, and isPending tells
// whether an upload runs. A new package (201) is said by a toast, and so is one with the same bytes
// that the repository had (200), which the API publishes into the distributions all the same.
// Whatever the API answered, the repository's package lists load again where they show; a missing
// distribution loads its distributions again too, and a denied upload (403) refreshes the
// permissions and the lists with their actions (invalidateOnForbidden).
export function useUploadPackage(repositoryId: string) {
  const queryClient = useQueryClient();
  const { mutateAsync, isPending } = useUploadPackageMutation();

  const upload = useCallback(
    async (file: File, distributions: ReadonlyArray<string>): Promise<UploadPackageResult> => {
      let result: UploadPackageResult;
      try {
        const response = await mutateAsync({
          repositoryID: repositoryId,
          data: file,
          params: { distribution: [...distributions] },
        });
        const name = packageLabel(response.data.data);
        if (response.status === 201) {
          showToast({ title: m.packageUploaded({ name }), variant: "success" });
        } else if (distributions.length > 0) {
          showToast({
            title: m.packageUploadExistedPublished({ name, distributions: listOf(distributions) }),
            variant: "success",
          });
        } else {
          showToast({ title: m.packageUploadExisted({ name }), variant: "neutral" });
        }
        result = { status: "uploaded" };
      } catch (error) {
        result = rejection(error);
        if (isDistributionNotFound(error)) {
          void queryClient.invalidateQueries({
            queryKey: getListRepositoryDistributionsQueryKey(repositoryId),
          });
        }
      }
      if (result.status !== "failed") {
        void invalidatePackageLists(queryClient, repositoryId);
      }
      return result;
    },
    [repositoryId, mutateAsync, queryClient],
  );
  return { upload, isPending };
}
