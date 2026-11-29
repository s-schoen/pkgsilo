import IconCheck from "@tabler/icons-react/icons/IconCheck";
import IconCopy from "@tabler/icons-react/icons/IconCopy";
import IconX from "@tabler/icons-react/icons/IconX";
import { useEffect, useRef, useState } from "react";
import { VisuallyHidden } from "react-aria-components/VisuallyHidden";

import { Button } from "@/components/ui/button";
import { Tooltip, TooltipTrigger } from "@/components/ui/tooltip";
import { m } from "@/paraglide/messages.js";

type CopyButtonProps = {
  // What a press writes to the clipboard.
  value: string;
  // The button's name, which its tooltip shows too: a message, "Copy" unless it says what it copies.
  label?: string;
  isDisabled?: boolean;
};

// How long the button shows the outcome of a copy, in ms.
const outcomeDuration = 2000;

type Outcome = "copied" | "failed";

// An icon button that writes value to the clipboard: <CopyButton value={key} label={m.copyKey()} />.
// It confirms a copy with a check icon and the tooltip "Copied", and a failure, as a browser that
// denies the clipboard, with an x icon and "Couldn't copy"; both stay for two seconds and are
// announced to a screen reader.
export function CopyButton({ value, label = m.copy(), isDisabled }: CopyButtonProps) {
  const [outcome, setOutcome] = useState<Outcome>();
  const [isHovered, setHovered] = useState(false);
  const timeout = useRef<ReturnType<typeof setTimeout>>(undefined);

  useEffect(() => () => clearTimeout(timeout.current), []);

  const show = (next: Outcome) => {
    setOutcome(next);
    clearTimeout(timeout.current);
    timeout.current = setTimeout(() => setOutcome(undefined), outcomeDuration);
  };

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      show("copied");
    } catch {
      show("failed");
    }
  };

  const outcomeText =
    outcome === "copied" ? m.copied() : outcome === "failed" ? m.copyFailed() : "";
  const icon = outcome === "copied" ? IconCheck : outcome === "failed" ? IconX : IconCopy;

  return (
    <>
      {/* The outcome shows while the pointer or the keyboard is still on the button. */}
      <TooltipTrigger isOpen={isHovered || outcome !== undefined} onOpenChange={setHovered}>
        <Button
          variant="ghost"
          icon={icon}
          aria-label={label}
          isDisabled={isDisabled}
          onPress={() => void copy()}
        />
        <Tooltip>{outcomeText || label}</Tooltip>
      </TooltipTrigger>
      <VisuallyHidden>
        <output>{outcomeText}</output>
      </VisuallyHidden>
    </>
  );
}
