import type { Cart } from "../cart";

/** Mọi điều quyết định có thu tiền được không. */
export interface Situation {
  cart: Pick<Cart, "status" | "damaged" | "locked" | "order"> & { lines: number };
  online: boolean;
  /** "unknown" là không đọc được ca, vì lỗi hoặc vì không có quyền. */
  shift: "loading" | "open" | "none" | "counting" | "unknown";
  /** Có dòng không bán được. */
  problem: boolean;
  quote: "quoting" | "ready" | "failed";
  /** Bản app này có phần thu tiền. */
  checkout: boolean;
}

const texts = {
  cart: "Chưa đọc được giỏ hàng",
  pending: "Chưa rõ đã thu tiền hay chưa",
  damaged: "Đọc lời báo ở trên trước khi thu tiền",
  empty: "Chưa có món nào",
  offline: "Mất kết nối máy chủ",
  loading_shift: "Đang kiểm tra ca",
  no_shift: "Chưa mở ca",
  counting: "Ca đang đếm két nên đã ngừng bán",
  line: "Có món không bán được",
  quoting: "Đang tính tiền",
  quote_failed: "Chưa tính được tiền",
  no_checkout: "Bản app này chưa thu tiền được",
};

export interface Lock {
  code: keyof typeof texts | "order";
  text: string;
}

/** Lý do nút thu tiền bị khóa, hoặc null. Nhiều lý do thì nói điều phải giải quyết trước. */
export function collectLock({ cart, online, shift, problem, quote, checkout }: Situation): Lock | null {
  const lock = (code: keyof typeof texts): Lock => ({ code, text: texts[code] });
  if (cart.status !== "ready") return lock("cart");
  if (cart.locked === "pending") return lock("pending");
  if (cart.order) return { code: "order", text: `Đơn ${cart.order.number} đang chờ thanh toán` };
  if (cart.damaged) return lock("damaged");
  if (cart.lines === 0) return lock("empty");
  if (!online) return lock("offline");
  // Ca "unknown" thì không khóa: server vẫn từ chối khi chưa mở ca, và lúc đó chắc chắn chưa ghi gì.
  if (shift === "none") return lock("no_shift");
  if (shift === "counting") return lock("counting");
  if (shift === "loading") return lock("loading_shift");
  if (problem) return lock("line");
  if (quote === "quoting") return lock("quoting");
  if (quote === "failed") return lock("quote_failed");
  return checkout ? null : lock("no_checkout");
}
