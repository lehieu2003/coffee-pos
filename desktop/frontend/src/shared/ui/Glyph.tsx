import type { Icon } from "@phosphor-icons/react/dist/lib/types";

/** Biểu tượng cỡ 20 theo màu chữ. Trình đọc màn hình bỏ qua nó, nên luôn đặt cạnh chữ hoặc trong phần tử có nhãn. */
export function Glyph({ icon: Shape }: { icon: Icon }) {
  return <Shape size={20} aria-hidden className="shrink-0" />;
}
