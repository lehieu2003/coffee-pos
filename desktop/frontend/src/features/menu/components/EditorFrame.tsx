import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { type ReactNode } from "react";
import { FormFrame } from "@/shared/ui/FormFrame";
import type { Editor } from "./useEditor";
import { Secondary } from "@/shared/ui/Button";
import { Notice } from "@/shared/ui/Notice";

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
