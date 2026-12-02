import IconCheck from "@tabler/icons-react/icons/IconCheck";
import {
  ListBox as AriaListBox,
  ListBoxItem as AriaListBoxItem,
} from "react-aria-components/ListBox";

import { m } from "@/paraglide/messages.js";

import type { ReactNode } from "react";
import type {
  ListBoxItemProps as AriaListBoxItemProps,
  ListBoxProps as AriaListBoxProps,
} from "react-aria-components/ListBox";

import styles from "@/components/ui/list-box/list-box.module.css";

type ListBoxProps<T> = Omit<AriaListBoxProps<T>, "className" | "style" | "renderEmptyState">;

// A list of options to pick from, of React Aria Components, which takes its props, such as items,
// selectionMode and onAction: <ListBox items={groups}>{(group) => <ListBoxItem id={group.id}>
// {group.name}</ListBoxItem>}</ListBox>. A Select and a ComboBox render one in their popover; it
// says "No results" while it's empty.
export function ListBox<T extends object>(props: ListBoxProps<T>) {
  return (
    <AriaListBox
      {...props}
      className={styles.listBox}
      renderEmptyState={() => <div className={styles.empty}>{m.noResults()}</div>}
    />
  );
}

type ListBoxItemProps = Omit<AriaListBoxItemProps, "children" | "className" | "style"> & {
  // The option's text: a name of the API's data, or a message. It's what a ComboBox's input shows
  // once the option is picked, and what it filters by.
  children: string;
  // A second line below the text, smaller, as an identity's @username: the API's data, or a
  // message. The option's name is its content, the text and this line: React Aria's label and
  // description slots would name it by the text alone, which axe rejects, since its visible text
  // must be part of its name (label-content-name-mismatch).
  description?: string;
  // A decorative element before the text, as an avatar, which the option hides from screen readers
  // (aria-hidden), so that it's never part of the option's name.
  leading?: ReactNode;
};

// An option of a ListBox: its text, and a check while it's selected; with a leading element and a
// description where it has them.
export function ListBoxItem({ children, description, leading, ...props }: ListBoxItemProps) {
  return (
    <AriaListBoxItem {...props} textValue={props.textValue ?? children} className={styles.item}>
      {leading !== undefined && (
        <span aria-hidden className={styles.leading}>
          {leading}
        </span>
      )}
      <span className={styles.texts}>
        <span className={styles.label}>{children}</span>
        {description !== undefined && <span className={styles.description}>{description}</span>}
      </span>
      <IconCheck aria-hidden className={styles.check} />
    </AriaListBoxItem>
  );
}
