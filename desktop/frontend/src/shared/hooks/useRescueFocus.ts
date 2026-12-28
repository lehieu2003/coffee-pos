import { useEffect, useRef } from "react";

/**
 * Lúc `gone` chuyển thành true, một phần của màn vừa biến mất, như khi mất quyền. Phần đó đang giữ focus thì đưa focus về
 * nội dung chính, để bàn phím không quay lại đầu trang. Focus đang ở phần còn lại thì để yên.
 */
export function useRescueFocus(gone: boolean): void {
  const before = useRef(gone);
  useEffect(() => {
    if (gone && !before.current && document.activeElement === document.body) document.querySelector("main")?.focus();
    before.current = gone;
  }, [gone]);
}
