// The parser takes seconds for some texts, and the page freezes meanwhile. The time grows with the square of
// what these limit, or faster. Within them, the slowest texts that we tried take about a second, and a
// description that a person writes stays far below.
const maxLength = 50_000;
const maxLines = 5000;
// The quotes and lists that a line starts with, and those of all lines.
const maxContainersPerLine = 100;
const maxContainers = 5000;
// The marks that the parser pairs with an earlier one: runs of *, _ and ~, and the ] of links.
const maxPairedMarks = 4000;

const lineBreak = /\r\n?|\n/g;
// The marks of quotes and lists that a line starts with, as in "> - 1. text".
const containers = /^(?:[ \t]*(?:>|(?:[-+*]|\d{1,9}[.)])(?=[ \t])))+/gm;
const container = />|[-+*]|\d+[.)]/g;
const pairedMark = /\*+|_+|~+|\]/g;

function count(text: string, pattern: RegExp) {
  return text.match(pattern)?.length ?? 0;
}

// Whether the parser of Markdown may take too long for a text, such as one of 6,000 lists in each other. It
// reads the text without parsing it, so a long block of code with many such marks counts as costly too.
export function isTooCostly(text: string) {
  if (
    text.length > maxLength ||
    count(text, lineBreak) >= maxLines ||
    count(text, pairedMark) > maxPairedMarks
  ) {
    return true;
  }
  const perLine = (text.match(containers) ?? []).map((marks) => count(marks, container));
  return (
    perLine.some((marks) => marks > maxContainersPerLine) ||
    perLine.reduce((total, marks) => total + marks, 0) > maxContainers
  );
}
