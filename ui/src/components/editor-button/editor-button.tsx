import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { showToast } from "@/components/ui/toast";
import { usePreloadIntent } from "@/hooks/use-preload-intent.ts";
import { m } from "@/paraglide/messages.js";

import type { OnDemand } from "@/lib/on-demand.ts";
import type { ComponentProps } from "react";

// Omit for each member of a union, which keeps the Button's rule that an icon alone needs a name.
type DistributiveOmit<Props, Key extends PropertyKey> = Props extends unknown
  ? Omit<Props, Key>
  : never;

type EditorButtonProps<Module> = DistributiveOmit<
  ComponentProps<typeof Button>,
  "onPress" | "isPending" | keyof ReturnType<typeof usePreloadIntent>
> & {
  // The module of the editor, which the buttons that open the same one share.
  editor: OnDemand<Module>;
  // Opens the editor, as an edit mode or a dialog, once its module has loaded.
  onPress: (module: Module) => void;
};

// A Button that opens something with an editor, whose module loads on demand, since CodeMirror is
// large: <EditorButton editor={markdownEditor} onPress={({ MarkdownEditor }) => …}>, where editor
// comes from onDemand() (@/lib/on-demand.ts).
//
// The load starts once the pointer rests on the button, it's focused, or a touch starts on it. A
// press before it's done shows the spinner, and onPress runs once it is, unless the button has
// unmounted by then. Only a press reports a failed load, as a toast, and the next one loads again.
export function EditorButton<Module>({ editor, onPress, ...props }: EditorButtonProps<Module>) {
  const [isPending, setPending] = useState(false);
  const isMounted = useRef(false);
  useEffect(() => {
    isMounted.current = true;
    return () => {
      isMounted.current = false;
    };
  }, []);

  const intentProps = usePreloadIntent(() => {
    editor.load().catch(() => {
      // The press loads it again, and reports a failure.
    });
  });

  const press = async () => {
    let module = editor.loaded();
    if (module === undefined) {
      setPending(true);
      try {
        module = await editor.load();
      } catch {
        if (isMounted.current) {
          setPending(false);
          showToast({ title: m.editorLoadFailed(), variant: "danger" });
        }
        return;
      }
      if (!isMounted.current) {
        return;
      }
      setPending(false);
    }
    onPress(module);
  };

  return <Button {...props} {...intentProps} isPending={isPending} onPress={() => void press()} />;
}
