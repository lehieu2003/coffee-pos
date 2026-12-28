import { type RefObject, useEffect, useState } from "react";

/** Khoảng tính là "sắp nhìn thấy", khoảng hai hàng ô món, để ảnh có sẵn trước khi cuộn đến. */
const margin = "300px 0px";

/** Vùng cuộn gần nhất chứa phần tử. Lề của IntersectionObserver chỉ có tác dụng với đúng vùng này. */
function scroller(element: Element): Element | null {
  for (let at = element.parentElement; at; at = at.parentElement) {
    if (/auto|scroll/.test(getComputedStyle(at).overflowY)) return at;
  }
  return null;
}

/** Cho biết phần tử đang hoặc sắp nằm trong vùng nhìn thấy của danh sách cuộn. */
export function useNear(ref: RefObject<Element | null>): boolean {
  const [near, setNear] = useState(false);
  useEffect(() => {
    const element = ref.current;
    if (!element) return;
    const observer = new IntersectionObserver((entries) => setNear(entries.at(-1)?.isIntersecting ?? false), {
      root: scroller(element),
      rootMargin: margin,
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, [ref]);
  return near;
}
