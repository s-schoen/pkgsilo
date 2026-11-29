import IconChevronLeft from "@tabler/icons-react/icons/IconChevronLeft";
import IconChevronRight from "@tabler/icons-react/icons/IconChevronRight";
import {
  Calendar as AriaCalendar,
  Button as AriaButton,
  CalendarCell,
  CalendarGrid,
  CalendarGridBody,
  CalendarGridHeader,
  CalendarHeaderCell,
  Heading,
} from "react-aria-components/Calendar";

import styles from "@/components/ui/date-picker/calendar.module.css";

// The month of the date picker's popover: a heading with the month, the buttons to the month before
// and after it, and the grid of its days. It takes its value, minValue and maxValue from the
// DatePicker around it, and React Aria names its buttons and days in the locale.
export function Calendar() {
  return (
    <AriaCalendar className={styles.calendar}>
      <header className={styles.header}>
        <AriaButton slot="previous" className={styles.navigation}>
          <IconChevronLeft aria-hidden className={styles.icon} />
        </AriaButton>
        <Heading className={styles.heading} />
        <AriaButton slot="next" className={styles.navigation}>
          <IconChevronRight aria-hidden className={styles.icon} />
        </AriaButton>
      </header>
      <CalendarGrid className={styles.grid}>
        <CalendarGridHeader>
          {(day) => <CalendarHeaderCell className={styles.weekday}>{day}</CalendarHeaderCell>}
        </CalendarGridHeader>
        <CalendarGridBody>
          {(date) => <CalendarCell date={date} className={styles.day} />}
        </CalendarGridBody>
      </CalendarGrid>
    </AriaCalendar>
  );
}
