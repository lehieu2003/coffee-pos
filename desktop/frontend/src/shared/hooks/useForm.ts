import { useEffect, useRef, useState } from "react";
import type { Question } from "@/platform/unsaved";

/** Một ô và lỗi của nó; rỗng là đúng. */
export type Check = [field: string, message: string];

/** Câu hỏi khi rời form trong lúc đang gửi: nội dung có thể đã được ghi. */
export const leavingWhileSaving: Question = {
  title: "Rời đi khi đang lưu?",
  message: "Rời đi lúc này thì không biết đã lưu được chưa.",
  action: "Vẫn rời đi",
};

/**
 * Lỗi và focus của các ô trong một form. Mỗi ô có một tên; ô nào có thể nhận focus thì gắn `ref={form.control(tên)}`.
 * `busy` là form đang khóa: focus chờ đến khi mở khóa, vì ô bị khóa không nhận được.
 */
export function useForm(busy: boolean) {
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [wanted, setWanted] = useState<{ field: string } | null>(null);
  const controls = useRef(new Map<string, HTMLElement>());
  const done = useRef<object | null>(null);

  useEffect(() => {
    if (!wanted || busy || done.current === wanted) return;
    done.current = wanted;
    controls.current.get(wanted.field)?.focus();
  }, [wanted, busy]);

  const error = (field: string): string => errors[field] ?? "";
  const setError = (field: string, message: string) => setErrors((now) => ({ ...now, [field]: message }));
  /** Đưa focus đến một ô sau lần dựng tới, nên ô vừa thêm cũng được. */
  const focus = (field: string) => setWanted({ field });
  const control = (field: string) => (element: HTMLElement | null) => {
    if (element) controls.current.set(field, element);
    else controls.current.delete(field);
  };

  return {
    error,
    setError,
    focus,
    control,
    /**
     * Thuộc tính của một ô nhập. Sửa ô thì xóa lỗi; rời ô đã có chữ thì kiểm tra bằng `problem`. Ô trống chờ đến lúc lưu,
     * và lỗi của server còn đó đến khi ô được sửa.
     */
    input: (field: string, value: string, onChange: (value: string) => void, problem: (value: string) => string) => ({
      value,
      onChange: (next: string) => {
        onChange(next);
        setError(field, "");
      },
      onBlur: () => {
        const message = value.trim() === "" ? "" : problem(value);
        if (message) setError(field, message);
      },
      error: error(field),
      readOnly: busy,
      ref: control(field),
    }),
    /** Hiện lỗi của mọi ô, theo thứ tự mắt nhìn, và đưa focus đến ô sai đầu tiên. Trả về true khi mọi ô đều đúng. */
    check: (checks: Check[]): boolean => {
      setErrors(Object.fromEntries(checks));
      const wrong = checks.find(([, message]) => message !== "");
      if (wrong) focus(wrong[0]);
      return !wrong;
    },
  };
}

export type Form = ReturnType<typeof useForm>;
