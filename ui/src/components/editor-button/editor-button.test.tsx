import { act, fireEvent, render, screen } from "@testing-library/react";
import { userEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { EditorButton } from "@/components/editor-button/editor-button.tsx";
import { Toaster, toastQueue } from "@/components/ui/toast";
import { onDemand } from "@/lib/on-demand.ts";
import { m } from "@/paraglide/messages.js";

const text = { edit: "Edit" };

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
});

afterEach(() => {
  toastQueue.clear();
  vi.useRealTimers();
});

// The button, with a loader that the test controls: each load waits until the test settles it.
function renderButton() {
  const loads: Array<{ resolve: (module: string) => void; reject: (error: Error) => void }> = [];
  const importModule = vi.fn<() => Promise<string>>(
    async () =>
      new Promise((resolve, reject) => {
        loads.push({ resolve, reject });
      }),
  );
  const onPress = vi.fn<(module: string) => void>();
  const editor = onDemand(importModule);
  const view = render(
    <>
      <EditorButton editor={editor} onPress={onPress}>
        {text.edit}
      </EditorButton>
      <Toaster />
    </>,
  );

  return {
    button: screen.getByRole("button", { name: text.edit }),
    importModule,
    onPress,
    unmountButton: () => {
      view.rerender(<Toaster />);
    },
    // Settle the last load, and wait until the button has reacted.
    succeed: async () =>
      act(async () => {
        loads.at(-1)?.resolve("module");
        await vi.advanceTimersByTimeAsync(0);
      }),
    fail: async () =>
      act(async () => {
        loads.at(-1)?.reject(new Error("The file is gone."));
        await vi.advanceTimersByTimeAsync(0);
      }),
    user: userEvent.setup({ advanceTimers: vi.advanceTimersByTime }),
  };
}

describe("EditorButton", () => {
  it("loads the editor once the pointer rests on the button, and only once", async () => {
    const { button, importModule, onPress, succeed, user } = renderButton();

    await user.hover(button);
    expect(importModule).not.toHaveBeenCalled();
    act(() => {
      vi.advanceTimersByTime(50);
    });
    expect(importModule).toHaveBeenCalledOnce();

    await succeed();
    await user.unhover(button);
    await user.hover(button);
    act(() => {
      vi.advanceTimersByTime(50);
    });
    act(() => {
      button.focus();
    });

    expect(importModule).toHaveBeenCalledOnce();
    expect(onPress).not.toHaveBeenCalled();
  });

  it("loads nothing for a pointer that only crosses the button", async () => {
    const { button, importModule, user } = renderButton();

    await user.hover(button);
    await user.unhover(button);
    act(() => {
      vi.advanceTimersByTime(100);
    });

    expect(importModule).not.toHaveBeenCalled();
  });

  it("loads the editor when the button is focused", async () => {
    const { button, importModule, user } = renderButton();

    await user.tab();

    expect(button).toHaveFocus();
    expect(importModule).toHaveBeenCalledOnce();
  });

  it("loads the editor when a touch starts on the button", () => {
    const { button, importModule } = renderButton();

    fireEvent.pointerDown(button, { pointerType: "touch", pointerId: 1, button: 0 });

    expect(button).not.toHaveFocus();
    expect(importModule).toHaveBeenCalledOnce();
  });

  it("shows the spinner for a press during the load, then runs the action once", async () => {
    const { button, importModule, onPress, succeed, user } = renderButton();

    await user.click(button);
    expect(button).toHaveAttribute("data-pending", "true");
    await user.click(button);
    expect(onPress).not.toHaveBeenCalled();

    await succeed();

    expect(onPress).toHaveBeenCalledExactlyOnceWith("module");
    expect(importModule).toHaveBeenCalledOnce();
    expect(button).not.toHaveAttribute("data-pending");
    expect(button).toHaveFocus();
  });

  it("runs the action at once for a press after the load", async () => {
    const { button, onPress, succeed, user } = renderButton();
    await user.tab();
    await succeed();

    // Synchronous, so that nothing can run in between.
    fireEvent.click(button);

    expect(onPress).toHaveBeenCalledExactlyOnceWith("module");
    expect(button).not.toHaveAttribute("data-pending");
  });

  it("reports a failed load of a press, and the next press loads again", async () => {
    const { button, fail, importModule, onPress, succeed, user } = renderButton();

    await user.click(button);
    await fail();

    expect(screen.getByRole("alertdialog", { name: m.editorLoadFailed() })).toBeInTheDocument();
    expect(button).not.toHaveAttribute("data-pending");
    expect(onPress).not.toHaveBeenCalled();

    await user.click(button);
    expect(importModule).toHaveBeenCalledTimes(2);
    await succeed();

    expect(onPress).toHaveBeenCalledExactlyOnceWith("module");
  });

  it("stays quiet about a load that fails before a press", async () => {
    const { button, fail, importModule, user } = renderButton();

    await user.tab();
    await fail();
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();

    await user.click(button);
    expect(importModule).toHaveBeenCalledTimes(2);
  });

  it.each(["succeed", "fail"] as const)(
    "does nothing once the button is gone, when its load would %s",
    async (outcome) => {
      const { button, onPress, unmountButton, user, ...load } = renderButton();
      await user.click(button);

      unmountButton();
      await load[outcome]();

      expect(onPress).not.toHaveBeenCalled();
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    },
  );
});
