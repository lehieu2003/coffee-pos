import { type MutationKey, useIsMutating, useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, isUnclear } from "@/platform/errors";
import { useForm } from "@/shared/hooks/useForm";
import { leavingWhileSaving, useUnsaved } from "@/platform/unsaved";
import type { Staff } from "../model/staff";
import type { StaffData } from "../api/useStaff";

/** Điều mà màn hình đưa cho khung đang mở. */
export interface StaffFormProps {
  data: StaffData;
  /** Khóa của mọi việc mà khung gửi, xem `usePanel`. */
  savingKey: MutationKey;
  isSaving: () => boolean;
  /** Người dùng muốn đóng khung: hỏi về nội dung chưa lưu trước. */
  onLeave: () => void;
  /** Đóng khung mà không hỏi. */
  onDone: () => void;
  /** Đưa người vừa lưu vào danh sách và cho thấy hàng của người đó. */
  onSaved: (person: Staff) => void;
}

interface Handlers<T> {
  onSuccess: (result: T) => void;
  onError: (err: Error) => void;
}

/**
 * Một việc ghi của khung đang mở. Việc trước chưa xong thì `run` không làm gì, nên hai việc của một khung không bao giờ
 * chạy cùng lúc. Lỗi nào cũng đọc lại danh sách: server có thể đã ghi, hoặc dữ liệu trên màn đã cũ.
 */
export function useRequest<V, T>(
  { savingKey, isSaving, data }: Pick<StaffFormProps, "savingKey" | "isSaving" | "data">,
  send: (input: V) => Promise<T>,
) {
  // Nội dung gửi có thể có mật khẩu, nên không giữ lại sau khi xong.
  const { mutate, isPending } = useMutation({ mutationKey: savingKey, mutationFn: send, gcTime: 0 });
  return {
    pending: isPending,
    run: (input: V, { onSuccess, onError }: Handlers<T>) => {
      if (isSaving()) return;
      mutate(input, {
        onSuccess,
        onError: (err) => {
          onError(err);
          data.recover(err);
        },
      });
    },
  };
}

/** Câu báo cho lỗi của một việc ghi. `unclear` là câu báo khi không rõ server đã ghi hay chưa. */
export function explain(err: Error, unclear: string): string {
  if (isUnclear(err)) return unclear;
  if (err instanceof ApiError && err.code === "last_manager") {
    return "Đây là quản lý đang hoạt động cuối cùng. Hãy thêm một quản lý khác trước.";
  }
  return err.message;
}

/** Các ô, lỗi chung và nội dung chưa lưu của một khung. `question` là câu hỏi khi rời khung, hoặc false. */
export function useStaffForm(savingKey: MutationKey, question: string | false) {
  const busy = useIsMutating({ mutationKey: savingKey }) > 0;
  const form = useForm(busy);
  const [failure, setFailure] = useState("");
  useUnsaved(busy ? leavingWhileSaving : question);
  return {
    form,
    busy,
    failure,
    clearFailure: () => setFailure(""),
    /** Hiện lỗi ở ô của nó khi ô đó nằm trong `fields`, không thì ngay trên nút chính. Trả về true khi lỗi ở ô. */
    report: (err: Error, unclear: string, fields: string[]): boolean => {
      const field = err instanceof ApiError ? (err.field?.split("[")[0] ?? "") : "";
      if (fields.includes(field)) {
        form.setError(field, err.message);
        form.focus(field);
        return true;
      }
      setFailure(explain(err, unclear));
      form.focus("save");
      return false;
    },
  };
}
