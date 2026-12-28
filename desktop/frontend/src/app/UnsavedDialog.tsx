import { Confirm } from "@/shared/ui/Confirm";
import { answer, useAsking } from "@/platform/unsaved";

/** Hộp hỏi trước khi bỏ nội dung chưa lưu, dùng chung cho mọi màn. */
export function UnsavedDialog() {
  const asking = useAsking();
  return (
    <Confirm
      open={asking !== null}
      title={asking?.question.title ?? ""}
      message={asking?.question.message}
      action={asking?.question.action ?? ""}
      dangerous
      onConfirm={() => answer(true)}
      onCancel={() => answer(false)}
    />
  );
}
