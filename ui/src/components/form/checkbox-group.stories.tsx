import { expect } from "storybook/test";
import { z } from "zod/v4";

import preview from "#.storybook/preview";
import { CheckboxGroup } from "@/components/form/checkbox-group.tsx";
import { useAppForm } from "@/components/form/use-app-form.ts";

import type { ComponentProps } from "react";

const schema = z.object({ distributions: z.array(z.string()).min(1) });

const publishLabel = "Publish";

// A form of one group, of which at least one box must be checked.
function PublishForm(props: ComponentProps<typeof CheckboxGroup>) {
  const form = useAppForm({
    defaultValues: { distributions: [] as Array<string> },
    validators: { onChange: schema, onSubmit: schema },
  });

  return (
    <form.AppForm>
      <form.Form>
        <form.AppField name="distributions">
          {(field) => <field.CheckboxGroup {...props} />}
        </form.AppField>
        <form.SubmitButton label={publishLabel} />
      </form.Form>
    </form.AppForm>
  );
}

const meta = preview.meta({
  component: CheckboxGroup,
  args: {
    label: "Publish into",
    items: [
      { id: "stable", label: "stable" },
      { id: "testing", label: "testing" },
    ],
  },
  render: (args) => <PublishForm {...args} />,
});

// A click checks a box, which the form takes.
export const Default = meta.story({
  play: async ({ canvas, userEvent }) => {
    const checkbox = canvas.getByRole("checkbox", { name: "testing" });

    await userEvent.click(checkbox);

    await expect(checkbox).toBeChecked();
    await expect(canvas.queryByRole("alert")).not.toBeInTheDocument();
  },
});

// Submitting with no box checked shows the schema's error under the group.
export const InvalidOnSubmit = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    const empty = schema.shape.distributions.safeParse([]).error?.issues[0]?.message ?? "";

    await userEvent.click(canvas.getByRole("button", { name: publishLabel }));

    await expect(canvas.getByRole("alert")).toHaveTextContent(empty);
    await expect(canvas.getByRole("group", { name: args.label })).toHaveAccessibleDescription(
      empty,
    );
  },
});
