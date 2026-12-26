import { NumberField } from "@/components/form/number-field.tsx";
import { highestMaxVersions } from "@/features/repositories/utils/repository-schema.ts";
import { m } from "@/paraglide/messages.js";

// Whole numbers only: the field takes no decimal separator.
const wholeNumber: Intl.NumberFormatOptions = { maximumFractionDigits: 0 };

// The field "Versions to keep" of the dialogs that create a distribution and change its limit of
// versions, whose hint says that 0 keeps all and that older versions get deleted. Render it in the
// form's field: <form.AppField name="maxVersions">{() => <MaxVersionsField />}</form.AppField>. It
// takes no negative number and no fraction; an empty one counts as 0 (maxVersionsOf).
export function MaxVersionsField() {
  return (
    <NumberField
      label={m.repositoryDistributionMaxVersions()}
      description={m.repositoryDistributionMaxVersionsHint()}
      minValue={0}
      maxValue={highestMaxVersions}
      step={1}
      formatOptions={wholeNumber}
    />
  );
}
