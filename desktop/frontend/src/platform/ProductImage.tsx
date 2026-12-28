import { useRef } from "react";
import { Picture } from "@/shared/ui/Picture";
import { useNear } from "@/shared/hooks/useNear";
import { useProductImage } from "./useProductImage";

/**
 * Ảnh của một món, lấp đầy chỗ chứa nó; chỗ chứa phải có sẵn cỡ. Chỉ tải khi sắp nhìn thấy, và trả bộ nhớ khi đã cuộn
 * qua. Chưa có, chưa tải xong hoặc tải lỗi thì hiện hình ly, nên ô món luôn dùng được ngay. Tên món đứng cạnh ảnh, nên
 * trình đọc màn hình bỏ qua ảnh.
 */
export function ProductImage({ id }: { id: string | undefined }) {
  const box = useRef<HTMLSpanElement>(null);
  const near = useNear(box);
  const blob = useProductImage(id, near);
  return (
    <span ref={box} className="block size-full">
      <Picture blob={near ? blob : null} />
    </span>
  );
}
