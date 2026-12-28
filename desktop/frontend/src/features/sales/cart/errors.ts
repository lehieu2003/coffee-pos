const messages = {
  not_ready: "Chưa đọc được giỏ hàng trên máy này. Hãy thử lại.",
  pending: "Chưa rõ kết quả của lần gửi trước. Hãy hỏi lại máy chủ trước khi làm tiếp.",
  order: "Giỏ này đã có đơn chờ thanh toán. Hãy thu tiền hoặc hủy đơn đó trước.",
  empty: "Giỏ hàng đang trống.",
  changed: "Giỏ hàng vừa thay đổi. Hãy xem lại trước khi thu tiền.",
  quantity: "Số lượng mỗi dòng phải từ 1 đến 99.",
  too_many_lines: "Mỗi đơn có tối đa 50 dòng.",
  line_gone: "Dòng này không còn trong giỏ.",
  held_full: "Máy này đã giữ đủ 20 giỏ lưu chờ. Hãy lấy lại hoặc xóa bớt.",
  held_gone: "Giỏ lưu chờ này không còn nữa.",
  save_failed: "Không lưu được dữ liệu trên máy này nên chưa gửi gì. Hãy kiểm tra dung lượng ổ đĩa rồi thử lại.",
  nothing_pending: "Không có yêu cầu nào để gửi.",
  sending: "Yêu cầu đang được gửi. Hãy chờ kết quả.",
  wrong_staff: "Yêu cầu này của người dùng khác nên không gửi được.",
  wrong_order: "Đơn này không phải là đơn của lần gửi đang chờ. Hãy kiểm tra lại mã đơn và tổng tiền.",
  expired: "Lần gửi này đã quá lâu nên không gửi lại được. Hãy tra cứu đơn để biết đã ghi hay chưa.",
};

/** Việc với giỏ bị từ chối ngay trên máy; chưa gửi gì đến server. `message` hiện được cho người dùng. */
export class CartError extends Error {
  override readonly name = "CartError";

  constructor(readonly code: keyof typeof messages) {
    super(messages[code]);
  }
}
