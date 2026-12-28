/** Khóa truy vấn của màn Ca, từ rộng đến hẹp. */
const all = ["shift"] as const;
const orders = ["shift-orders"] as const;

export const shiftKeys = {
  all,
  current: [...all, "current"] as const,
  history: [...all, "history"] as const,
  /** Đơn chờ thanh toán; đứng riêng vì đổi theo topic `orders`. */
  orders,
  waiting: (wanted: boolean) => [...orders, "waiting", wanted] as const,
};
