import type { Schemas } from "@/lib/api";

/** Một món được chọn. Giữ id để gửi và tên để hiện; không giữ giá, vì giá luôn lấy từ `quoteOrder`. */
export interface CartItem {
  product_id: string;
  product_name: string;
  variant_id: string;
  variant_name: string;
  modifiers: { id: string; name: string }[];
  quantity: number;
  note: string;
}

export interface CartLine extends CartItem {
  /** Chỉ có trên máy này, để sửa đúng dòng. */
  id: string;
}

export interface HeldCart {
  id: string;
  /** Lúc cất, theo giờ của máy. */
  at: string;
  note: string;
  lines: CartLine[];
}

/** Một việc ghi có `Idempotency-Key`, theo operation của hợp đồng. */
export type SaleRequest =
  | { operation: "createOrder"; body: Schemas["OrderInput"] }
  | { operation: "payOrder"; order_id: string; body: Schemas["PaymentInput"] }
  | { operation: "cancelOrder"; order_id: string; body: Schemas["OrderCancel"] };

/** Một việc ghi chưa rõ kết quả. */
export interface Pending {
  key: string;
  operation: SaleRequest["operation"];
  /** Đơn được thu hoặc hủy; null với `createOrder`. */
  order_id: string | null;
  /** Nguyên văn nội dung. Luôn gửi đúng chuỗi này, vì server coi khác thứ tự hay khác dạng Unicode là nội dung khác. */
  body: string;
  /** Lúc tạo khóa, theo giờ của máy. */
  at: string;
}

/** Giỏ của một người. */
export interface OwnCart {
  lines: CartLine[];
  /** Ghi chú của giỏ lưu chờ vừa lấy lại. */
  note: string;
  /** Đơn đã tạo từ giỏ này và đang chờ thanh toán. */
  order: { id: string; number: string } | null;
  pending: Pending | null;
}

/** Nội dung file: giỏ của từng nhân viên, và các giỏ lưu chờ chung của máy. */
export interface CartFile {
  version: 1;
  carts: Record<string, OwnCart>;
  held: HeldCart[];
}

export const emptyCart: OwnCart = { lines: [], note: "", order: null, pending: null };
export const emptyFile: CartFile = { version: 1, carts: {}, held: [] };

const messages = {
  not_ready: "Chưa đọc được giỏ hàng trên máy này. Hãy thử lại.",
  pending: "Chưa rõ kết quả của lần gửi trước. Hãy hỏi lại máy chủ trước khi làm tiếp.",
  order: "Giỏ này đã có đơn chờ thanh toán. Hãy thu tiền hoặc hủy đơn đó trước.",
  empty: "Giỏ hàng đang trống.",
  changed: "Giỏ hàng vừa thay đổi. Hãy xem lại trước khi thu tiền.",
  quantity: "Số lượng mỗi dòng phải từ 1 đến 99.",
  too_many_lines: "Mỗi đơn có tối đa 50 dòng.",
  held_full: "Máy này đã giữ đủ 20 giỏ lưu chờ. Hãy lấy lại hoặc xóa bớt.",
  held_gone: "Giỏ lưu chờ này không còn nữa.",
  save_failed: "Không lưu được dữ liệu trên máy này nên chưa gửi gì. Hãy kiểm tra dung lượng ổ đĩa rồi thử lại.",
  nothing_pending: "Không có yêu cầu nào để gửi.",
  sending: "Yêu cầu đang được gửi. Hãy chờ kết quả.",
  wrong_staff: "Yêu cầu này của người dùng khác nên không gửi được.",
  expired: "Lần gửi này đã quá lâu nên không gửi lại được. Hãy tra cứu đơn để biết đã ghi hay chưa.",
};

/** Việc với giỏ bị từ chối ngay trên máy; chưa gửi gì đến server. `message` hiện được cho người dùng. */
export class CartError extends Error {
  override readonly name = "CartError";

  constructor(readonly code: keyof typeof messages) {
    super(messages[code]);
  }
}
