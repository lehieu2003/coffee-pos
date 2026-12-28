import { textLength } from "@/shared/format/text";

/** Các hàm ở đây trả về câu báo lỗi hiện ngay dưới ô, rỗng khi ô đúng. */

export const usernameRule = "2 đến 50 ký tự: chữ không dấu, số, dấu . _ -";
export const passwordRule = "Từ 10 đến 128 ký tự";

/** Tên ở dạng server lưu, để so xem có sửa không. */
export const cleanName = (name: string): string => name.trim().normalize("NFC");

export function nameProblem(name: string): string {
  const n = textLength(cleanName(name));
  if (n === 0) return "Nhập tên hiển thị";
  return n > 100 ? "Tên dài quá 100 ký tự. Hãy viết ngắn lại." : "";
}

export function usernameProblem(username: string): string {
  const text = username.trim();
  if (text === "") return "Nhập tên đăng nhập";
  return /^[A-Za-z0-9._-]{2,50}$/.test(text) ? "" : "Chỉ dùng chữ không dấu, số, dấu . _ - và từ 2 đến 50 ký tự";
}

export function passwordProblem(password: string): string {
  const n = textLength(password);
  if (n === 0) return "Nhập mật khẩu";
  if (n < 10) return "Mật khẩu cần ít nhất 10 ký tự";
  return n > 128 ? "Mật khẩu dài quá 128 ký tự. Hãy đặt ngắn lại." : "";
}

export const currentProblem = (password: string): string => (password === "" ? "Nhập mật khẩu hiện tại" : "");
