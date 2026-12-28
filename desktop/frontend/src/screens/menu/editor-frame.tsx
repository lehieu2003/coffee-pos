import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { type ReactNode, useId } from "react";
import { Secondary } from "@/components/button";
import { Notice } from "@/components/feedback";
import { FormFrame } from "@/components/form-frame";
import type { Editor } from "./use-editor";

interface EditorFrameProps {
  editor: Editor;
  onLeave: () => void;
  children: ReactNode;
}

/** Khung của form món, nhóm và danh mục, kèm lời báo xung đột. */
export function EditorFrame({ editor, onLeave, children }: EditorFrameProps) {
  const { title, busy, saving, form, failure, conflict, submit, replace } = editor;
  return (
    <FormFrame
      title={title}
      busy={busy}
      saving={saving}
      failure={failure}
      notice={
        conflict && (
          <>
            <Notice tone="warning" icon={WarningCircleIcon} alert>
              {conflict}
            </Notice>
            <Secondary label="Tải bản mới" disabled={busy} onClick={replace} />
          </>
        )
      }
      saveRef={form.control("save")}
      onSubmit={submit}
      onClose={onLeave}
    >
      {children}
    </FormFrame>
  );
}

/** Một phần của form, có tiêu đề và cách phần trên bằng một đường kẻ. */
export function Section({ title, children }: { title: string; children: ReactNode }) {
  const id = useId();
  return (
    <div role="group" aria-labelledby={id} className="flex flex-col items-start gap-16 border-t border-line pt-16">
      <h3 id={id} className="text-heading font-semibold">
        {title}
      </h3>
      {children}
    </div>
  );
}
