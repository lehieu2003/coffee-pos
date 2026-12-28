/** Thay đổi ảnh chưa lưu của món: file mới, bỏ ảnh đang có, hoặc null là giữ nguyên. */
export type PhotoChange = File | "remove" | null;

const maxSize = 10 * 1024 * 1024;
const accepted = ["image/jpeg", "image/png", "image/webp"];

/** Loại file mà hộp chọn cho phép. Có cả HEIC, để người dùng được giải thích thay vì thấy file bị mờ. */
export const pickable = [...accepted, "image/heic", "image/heif", ".heic", ".heif"].join(",");

export const brokenPhoto = "Không mở được ảnh này. Ảnh có thể bị hỏng, hãy chọn ảnh khác";

/** Lý do không dùng được file, biết ngay không cần gửi; rỗng là dùng được. Server vẫn kiểm tra nội dung. */
export function checkPhoto({ name, type, size }: File): string {
  if (/hei[cf]/i.test(type) || /\.hei[cf]$/i.test(name)) {
    return (
      "Ảnh HEIC của iPhone chưa dùng được. Hãy đổi sang JPEG rồi chọn lại: trên máy Mac, mở ảnh bằng Xem trước, chọn " +
      "Tệp > Xuất. Để iPhone chụp sẵn JPEG, vào Cài đặt > Camera > Định dạng, chọn Tương thích nhất"
    );
  }
  // Hệ điều hành không biết loại file thì để server xem nội dung.
  if (type && !accepted.includes(type)) return "File này không phải ảnh JPEG, PNG hoặc WebP. Hãy chọn ảnh khác";
  if (size === 0) return brokenPhoto;
  if (size > maxSize) return "Ảnh lớn hơn 10 MB. Hãy thu nhỏ hoặc chọn ảnh khác";
  return "";
}
