import { CalendarDate, getLocalTimeZone, today } from "@internationalized/date";
import { expect, fn, screen, waitFor, within } from "storybook/test";

import preview from "#.storybook/preview";
import { DatePicker } from "@/components/ui/date-picker";

const christmasEve = new CalendarDate(2026, 12, 24);

const meta = preview.meta({
  component: DatePicker,
  args: { label: "Expires on", onChange: fn() },
});

// The button opens the calendar at the value's month, and a click on a day picks it and closes the
// calendar.
export const Default = meta.story({
  args: { defaultValue: new CalendarDate(2026, 12, 10) },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button"));

    const dialog = await screen.findByRole("dialog");
    await expect(within(dialog).getByRole("heading")).toHaveTextContent("December 2026");

    await userEvent.click(within(dialog).getByRole("button", { name: /December 24, 2026/ }));

    await expect(args.onChange).toHaveBeenCalledWith(christmasEve);
    await expect(canvas.getByRole("group")).toHaveTextContent(/12.*24.*2026/);
    // The calendar leaves with its animation, and the focus returns to the button.
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
    await waitFor(async () => {
      await expect(canvas.getByRole("button")).toHaveFocus();
    });
  },
});

// The user types the day into the segments, month, day and year in English, each moving on to the
// next once it's full.
export const Typed = meta.story({
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.tab();
    await expect(canvas.getAllByRole("spinbutton")[0]).toHaveFocus();

    await userEvent.keyboard("12242026");

    await expect(args.onChange).toHaveBeenLastCalledWith(christmasEve);
  },
});

// The keyboard opens the calendar from its button, moves through the days with the arrow keys and
// picks one with Enter.
export const PickedWithKeyboard = meta.story({
  args: { defaultValue: new CalendarDate(2026, 12, 23) },
  play: async ({ args, canvas, userEvent }) => {
    // The three segments, then the button.
    await userEvent.tab();
    await userEvent.tab();
    await userEvent.tab();
    await userEvent.tab();
    await expect(canvas.getByRole("button")).toHaveFocus();
    await userEvent.keyboard("{Enter}");

    const dialog = await screen.findByRole("dialog");
    // The focus starts on the picked day.
    await waitFor(async () => {
      await expect(within(dialog).getByRole("button", { name: /December 23, 2026/ })).toHaveFocus();
    });
    await userEvent.keyboard("{ArrowRight}{Enter}");

    await expect(args.onChange).toHaveBeenCalledWith(christmasEve);
    await waitFor(async () => {
      await expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    });
  },
});

// With minValue tomorrow, only future days can be picked: today is disabled in the calendar.
export const FutureOnly = meta.story({
  args: { minValue: today(getLocalTimeZone()).add({ days: 1 }) },
  play: async ({ args, canvas, userEvent }) => {
    await userEvent.click(canvas.getByRole("button"));

    const dialog = await screen.findByRole("dialog");
    const todayCell = within(dialog).getByRole("button", { name: /Today/ });
    await expect(todayCell).toHaveAttribute("aria-disabled", "true");

    await userEvent.click(todayCell);

    await expect(args.onChange).not.toHaveBeenCalled();
  },
});

// A typed day before minValue marks the field invalid.
export const TypedBeforeMinValue = meta.story({
  args: { minValue: new CalendarDate(2026, 12, 1), defaultValue: new CalendarDate(2026, 11, 30) },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("group")).toHaveAttribute("data-invalid", "true");
  },
});

// The calendar, open on the value's month.
export const Open = meta.story({
  args: { defaultValue: christmasEve, defaultOpen: true },
  play: async () => {
    const dialog = await screen.findByRole("dialog");

    // The calendar enters with its animation.
    await waitFor(async () => {
      await expect(within(dialog).getByRole("grid")).toBeVisible();
    });
    // The grid's cell of the picked day is the selected one.
    await expect(within(dialog).getByRole("gridcell", { selected: true })).toHaveTextContent("24");
  },
});

// The segments follow the locale: day, month and year in German.
export const German = meta.story({
  args: { label: "Läuft ab am", defaultValue: christmasEve },
  globals: { locale: "de" },
  play: async ({ canvas }) => {
    await expect(canvas.getByRole("group")).toHaveTextContent(/24.*12.*2026/);
    await expect(canvas.getByRole("button")).toHaveAccessibleName(/^Kalender/);
  },
});

// The calendar in German, its weeks starting on Monday.
export const GermanOpen = meta.story({
  args: { label: "Läuft ab am", defaultValue: christmasEve, defaultOpen: true },
  globals: { locale: "de" },
  play: async () => {
    const dialog = await screen.findByRole("dialog");

    await expect(within(dialog).getByRole("heading")).toHaveTextContent("Dezember 2026");
    // The weekdays' header, which React Aria hides from a screen reader, since each day's name
    // holds its weekday.
    await expect(within(dialog).getByRole("grid")).toHaveTextContent(/^MDMDFSS/);
  },
});

export const WithDescription = meta.story({
  args: { description: "The key stops working at the start of this day." },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByText(args.description ?? "")).toBeVisible();
  },
});

// An invalid date picker shows its error.
export const Invalid = meta.story({
  args: { isInvalid: true, errorMessage: "Pick a day in the future.", defaultValue: christmasEve },
  play: async ({ args, canvas }) => {
    await expect(canvas.getByRole("alert")).toHaveTextContent(args.errorMessage ?? "");
    await expect(canvas.getByRole("group")).toHaveAttribute("data-invalid", "true");
  },
});

// A disabled date picker neither opens nor takes input.
export const Disabled = meta.story({
  args: { isDisabled: true, defaultValue: christmasEve },
  play: async ({ canvas, userEvent }) => {
    const button = canvas.getByRole("button");

    await userEvent.click(button);

    await expect(button).toBeDisabled();
    await expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    for (const segment of canvas.getAllByRole("spinbutton")) {
      await expect(segment).toHaveAttribute("aria-disabled", "true");
    }
  },
});
