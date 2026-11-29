import { CalendarDate, getLocalTimeZone, today } from "@internationalized/date";
import { expect, screen, within } from "storybook/test";
import { z } from "zod/v4";

import preview from "#.storybook/preview";
import { DatePicker } from "@/components/form/date-picker.tsx";
import { useAppForm } from "@/components/form/use-app-form.ts";

const schema = z.object({ expiresOn: z.instanceof(CalendarDate) });

const text = { label: "Expires on", submit: "Save" };

// A form of one date picker, which must have a day in the future.
function ExpiryForm() {
  const form = useAppForm({
    defaultValues: { expiresOn: null as CalendarDate | null },
    validators: { onChange: schema },
  });

  return (
    <form.AppForm>
      <form.Form>
        <form.AppField name="expiresOn">
          {(field) => (
            <field.DatePicker
              label={text.label}
              minValue={today(getLocalTimeZone()).add({ days: 1 })}
            />
          )}
        </form.AppField>
        <form.SubmitButton label={text.submit} />
      </form.Form>
    </form.AppForm>
  );
}

const meta = preview.meta({
  component: DatePicker,
  args: { label: text.label },
  render: () => <ExpiryForm />,
});

// The picked day becomes the field's value, which the schema takes.
export const Default = meta.story({
  play: async ({ canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button", { name: /Calendar/ }));
    const dialog = await screen.findByRole("dialog");
    await userEvent.click(within(dialog).getAllByRole("button", { name: "Next" })[0]);
    // The first day of next month is always in the future.
    await userEvent.click(within(dialog).getAllByRole("button", { name: /\b1, \d{4}/ })[0]);

    await expect(canvas.getByRole("group")).not.toHaveTextContent(/mm|dd|yyyy/);
    await expect(canvas.queryByRole("alert")).not.toBeInTheDocument();
  },
});

// Submitting without a day shows the schema's error.
export const InvalidOnSubmit = meta.story({
  play: async ({ canvas, userEvent }) => {
    const missing = schema.shape.expiresOn.safeParse(null).error?.issues[0]?.message ?? "";

    await userEvent.click(canvas.getByRole("button", { name: text.submit }));

    await expect(canvas.getByRole("alert")).toHaveTextContent(missing);
  },
});
