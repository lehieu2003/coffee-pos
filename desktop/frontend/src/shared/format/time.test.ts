import { expect, test } from "vitest";
import { formatTime } from "./time";

test("hôm nay thì chỉ có giờ, ngày khác thì thêm ngày; luôn theo giờ Việt Nam", () => {
  const now = new Date("2026-12-28T03:00:00Z");
  expect(formatTime("2026-12-28T02:05:00Z", now)).toBe("09:05");
  // 23:30 hôm trước theo UTC vẫn là hôm nay ở Việt Nam.
  expect(formatTime("2026-12-27T17:30:00Z", now)).toBe("00:30");
  expect(formatTime("2026-12-27T16:59:00Z", now)).toBe("23:59 27/12");
});
