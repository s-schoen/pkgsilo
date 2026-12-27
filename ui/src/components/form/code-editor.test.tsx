import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it } from "vitest";

import { useAppForm } from "@/components/form/use-app-form.ts";
// The form loads the editor's code lazily: imported here, it loads before the test starts, outside
// its timeout.
import "@/components/ui/code-editor";

function SourceForm() {
  const form = useAppForm({ defaultValues: { source: "" } });

  return (
    <>
      <form.AppField name="source">{(field) => <field.CodeEditor label="Source" />}</form.AppField>
      <form.Subscribe selector={(state) => state.values.source}>
        {(source) => <output>{source}</output>}
      </form.Subscribe>
    </>
  );
}

// The stories test the editor in a browser. This shows that a test in jsdom can use it, as those of
// the pages do.
it("takes what the user types and pastes in jsdom", async () => {
  const user = userEvent.setup();
  render(<SourceForm />);

  await user.click(await screen.findByRole("textbox", { name: "Source" }));
  await user.paste("permit (principal, action, resource)");
  await user.keyboard(";");

  expect(screen.getByRole("status")).toHaveTextContent("permit (principal, action, resource);");
});
