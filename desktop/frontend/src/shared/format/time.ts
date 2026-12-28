const zone = "Asia/Ho_Chi_Minh";
const clock = new Intl.DateTimeFormat("vi-VN", {
  timeZone: zone,
  hour: "2-digit",
  minute: "2-digit",
  hourCycle: "h23",
});
const date = new Intl.DateTimeFormat("vi-VN", { timeZone: zone, day: "2-digit", month: "2-digit", year: "numeric" });

/** Viết một lúc theo giờ Việt Nam: 09:05 khi là hôm nay, 09:05 27/12 khi là ngày khác. */
export function formatTime(iso: string, now = new Date()): string {
  const at = new Date(iso);
  const parts = Object.fromEntries(date.formatToParts(at).map((p) => [p.type, p.value]));
  const time = clock.format(at);
  return date.format(at) === date.format(now) ? time : `${time} ${parts.day}/${parts.month}`;
}
