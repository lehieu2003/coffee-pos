import type { Schemas } from "@/platform/api";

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
  /**
   * Các `createOrder` chưa thấy đơn nào, nhưng lần gửi đầu có thể còn trên đường và được ghi sau: bị từ chối ở lần gửi lại,
   * hoặc thu ngân tra cứu không thấy. Gửi lại đúng nội dung thì phải dùng lại khóa, để server gộp hai yêu cầu làm một.
   * Mới nhất ở cuối.
   */
  refused: Pending[];
}

/** Những gì cần biết về một đơn trên server để cập nhật giỏ. */
export type FoundOrder = Pick<Schemas["Order"], "id" | "number" | "total" | "status" | "payment_status">;

/** Nội dung file: giỏ của từng nhân viên, và các giỏ lưu chờ chung của máy. */
export interface CartFile {
  version: 1;
  carts: Record<string, OwnCart>;
  held: HeldCart[];
  /** File trước bị hỏng và thu ngân chưa xác nhận đã đọc cảnh báo. */
  damaged: boolean;
}

export const emptyCart: OwnCart = { lines: [], note: "", order: null, pending: null, refused: [] };
export const emptyFile: CartFile = { version: 1, carts: {}, held: [], damaged: false };
