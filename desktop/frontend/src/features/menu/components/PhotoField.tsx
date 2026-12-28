import { ImageIcon } from "@phosphor-icons/react/dist/csr/Image";
import { type DragEvent, useEffect, useId, useRef, useState } from "react";
import { ProductImage } from "@/platform/ProductImage";
import type { Form } from "@/shared/hooks/useForm";
import { Secondary } from "@/shared/ui/Button";
import { Confirm } from "@/shared/ui/Confirm";
import { Picture } from "@/shared/ui/Picture";
import { brokenPhoto, checkPhoto, type PhotoChange, pickable } from "../model/photo";

interface PhotoFieldProps {
  /** Tên món, để hỏi lại khi bỏ ảnh. */
  name: string;
  /** Mã ảnh đã lưu của món. */
  saved: string | undefined;
  change: PhotoChange;
  onChange: (change: PhotoChange) => void;
  form: Form;
  busy: boolean;
}

/** Thả file trượt ra ngoài ô thì trình duyệt mở file đó thay cho app, nên chặn ở cả cửa sổ. */
function useStrayDrops() {
  useEffect(() => {
    const stop = (event: Event) => event.preventDefault();
    window.addEventListener("dragover", stop);
    window.addEventListener("drop", stop);
    return () => {
      window.removeEventListener("dragover", stop);
      window.removeEventListener("drop", stop);
    };
  }, []);
}

/** Ảnh của món: xem trước, chọn hoặc thả file, và bỏ ảnh. Mọi thay đổi chờ nút "Lưu" của form. */
export function PhotoField({ name, saved, change, onChange, form, busy }: PhotoFieldProps) {
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const [asking, setAsking] = useState(false);
  const [over, setOver] = useState(false);
  useStrayDrops();

  const error = form.error("image");
  const pick = (file: File | undefined) => {
    if (!file || busy) return;
    const problem = checkPhoto(file);
    form.setError("image", problem);
    if (!problem) onChange(file);
  };
  const reset = () => {
    onChange(null);
    form.setError("image", "");
    // Nút vừa bấm sẽ biến mất.
    form.focus("image");
  };
  const drag = (inside: boolean) => (event: DragEvent) => {
    event.preventDefault();
    setOver(inside && !busy);
  };

  const shown = (change !== null && change !== "remove") || (saved !== undefined && change !== "remove");
  return (
    // oxlint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- Thả file là cách thêm; nút "Chọn ảnh" làm cùng việc.
    <div
      role="group"
      aria-labelledby={id}
      aria-describedby={error ? `${id}-hint ${id}-error` : `${id}-hint`}
      className="flex w-full flex-col gap-8"
      onDragOver={drag(true)}
      onDragLeave={drag(false)}
      onDrop={(event) => {
        drag(false)(event);
        pick(event.dataTransfer.files[0]);
      }}
    >
      <span id={id}>Ảnh</span>
      <div className="flex items-start gap-16">
        <div
          className={`aspect-photo w-column shrink-0 overflow-hidden rounded-control border ${over ? "border-accent outline-2 outline-accent" : "border-line"}`}
        >
          {change === null ? (
            <ProductImage id={saved} />
          ) : (
            <Picture
              blob={change === "remove" ? null : change}
              onBroken={() => {
                onChange(null);
                form.setError("image", brokenPhoto);
              }}
            />
          )}
        </div>
        <div className="flex min-w-0 grow flex-col gap-8">
          <Secondary
            wide
            icon={ImageIcon}
            label={shown ? "Đổi ảnh" : "Chọn ảnh"}
            disabled={busy}
            onClick={() => input.current?.click()}
            ref={form.control("image")}
          />
          {change !== null && saved !== undefined && (
            <Secondary wide label="Dùng lại ảnh cũ" disabled={busy} onClick={reset} />
          )}
          {change !== null && saved === undefined && <Secondary wide label="Bỏ ảnh" disabled={busy} onClick={reset} />}
          {change === null && saved !== undefined && (
            <Secondary wide label="Bỏ ảnh" disabled={busy} onClick={() => setAsking(true)} />
          )}
        </div>
      </div>
      <input
        ref={input}
        type="file"
        hidden
        accept={pickable}
        onChange={(event) => {
          pick(event.target.files?.[0]);
          // Chọn lại đúng file đó vẫn phải báo.
          event.target.value = "";
        }}
      />
      <p id={`${id}-hint`} className="text-small text-muted">
        JPEG, PNG hoặc WebP, tối đa 10 MB. Có thể kéo ảnh thả vào đây.
      </p>
      {error && (
        <p id={`${id}-error`} role="alert" className="text-small text-danger">
          {error}
        </p>
      )}
      <Confirm
        open={asking}
        title={`Bỏ ảnh của ${name}?`}
        message="Ảnh được bỏ khi bạn bấm Lưu. Món vẫn bán bình thường."
        action="Bỏ ảnh"
        dangerous
        onConfirm={() => {
          setAsking(false);
          onChange("remove");
          form.setError("image", "");
          form.focus("image");
        }}
        onCancel={() => setAsking(false)}
      />
    </div>
  );
}
