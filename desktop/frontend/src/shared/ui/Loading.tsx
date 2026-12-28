import { useEffect, useState } from "react";
import { centered } from "./centered";

/** Giữ chỗ cho nội dung đang tải, và chỉ báo "Đang tải" sau 300 ms để việc nhanh không làm màn hình nhấp nháy. */
export function Loading() {
  const [late, setLate] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setLate(true), 300);
    return () => clearTimeout(timer);
  }, []);
  return (
    <div role="status" className={centered}>
      {late && (
        <>
          <span className="spinner" />
          <span className="sr-only">Đang tải</span>
        </>
      )}
    </div>
  );
}
