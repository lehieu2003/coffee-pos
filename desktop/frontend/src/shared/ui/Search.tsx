import { type InputProps, Input } from "./Input";

/** Ô tìm trên danh sách. Esc xóa chữ trong ô; ô trống thì Esc làm việc khác, như đóng khung chi tiết. */
export function Search({ onKeyDown, ...props }: InputProps) {
  return (
    <Input
      role="searchbox"
      enterKeyHint="search"
      {...props}
      onKeyDown={(event) => {
        if (event.key === "Escape" && props.value !== "") {
          event.preventDefault();
          props.onChange("");
        }
        onKeyDown?.(event);
      }}
    />
  );
}
