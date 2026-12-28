import { useState } from "react";
import type { Problem } from "@/platform/session";
import { Secondary } from "@/shared/ui/Button";
import { takeFocus } from "@/shared/ui/press";
import { Input } from "@/shared/ui/Input";

interface ServerProps {
  address: string;
  /** Đổi máy chủ. Trả về lỗi để hiện, hoặc null khi xong. */
  onSave: (address: string) => Promise<Problem | null>;
}

/** Mục sửa địa chỉ máy chủ, đóng sẵn vì chỉ dùng khi cài đặt. */
export function Server({ address, onSave }: ServerProps) {
  const [open, setOpen] = useState(false);
  const [value, setValue] = useState(address);
  const [error, setError] = useState("");
  const save = async () => {
    const problem = await onSave(value).catch(() => ({ message: "Chưa đổi được máy chủ. Hãy thử lại." }));
    setError(problem?.message ?? "");
    if (!problem) setOpen(false);
  };
  return (
    <>
      <button
        type="button"
        aria-expanded={open}
        onClick={(event) => {
          takeFocus(event);
          setOpen(!open);
        }}
        className="min-h-44 self-center rounded-control px-16 text-muted transition-colors hover:bg-surface-hover active:bg-surface-pressed"
      >
        Máy chủ
      </button>
      {open && (
        <form
          noValidate
          className="flex flex-col gap-16"
          onSubmit={(event) => {
            event.preventDefault();
            void save();
          }}
        >
          <Input
            label="Địa chỉ máy chủ"
            inputMode="url"
            error={error}
            value={value}
            onChange={(next) => {
              setValue(next);
              setError("");
            }}
          />
          <Secondary label="Lưu" submit wide />
        </form>
      )}
    </>
  );
}
