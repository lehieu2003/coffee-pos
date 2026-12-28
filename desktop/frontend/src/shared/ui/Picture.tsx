import { CoffeeIcon } from "@phosphor-icons/react/dist/csr/Coffee";
import { useCallback } from "react";

interface PictureProps {
  /** Nội dung ảnh, không có thì hiện hình ly. */
  blob: Blob | null | undefined;
  /** Ảnh không mở được. */
  onBroken?: () => void;
}

/** Ảnh cắt vừa chỗ chứa, trên nền có hình ly khi chưa có ảnh. Chỉ để minh họa cho chữ đứng cạnh. */
export function Picture({ blob, onBroken }: PictureProps) {
  // Địa chỉ tạm của ảnh giữ bộ nhớ đến khi được trả lại, nên nó sống đúng bằng thẻ img.
  const show = useCallback(
    (img: HTMLImageElement) => {
      if (!blob) return;
      const url = URL.createObjectURL(blob);
      img.src = url;
      return () => URL.revokeObjectURL(url);
    },
    [blob],
  );
  return (
    <span className="relative grid size-full place-items-center overflow-hidden bg-surface text-field">
      <CoffeeIcon size={24} aria-hidden />
      {blob && (
        <img
          ref={show}
          alt=""
          decoding="async"
          draggable={false}
          onError={onBroken}
          className="absolute inset-0 size-full object-cover"
        />
      )}
    </span>
  );
}
