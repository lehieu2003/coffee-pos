import type { Schemas } from "@/platform/api";
import type { ApiError } from "@/platform/errors";
import { formatMoney } from "@/shared/format/money";
import type { Operation, Pending } from "./request";

const names = { in: "khoản thu", out: "khoản chi" };

/** Điều chưa biết về một lần gửi, kèm đúng những gì đã gửi để người dùng nhận ra nó. */
export function describePending({ operation, body }: Pending): string {
  switch (operation) {
    case "openShift": {
      const { opening_cash } = JSON.parse(body) as Schemas["ShiftOpen"];
      return `Chưa rõ đã mở ca với ${formatMoney(opening_cash)} hay chưa.`;
    }
    case "addCashMovement": {
      const { kind, amount, reason } = JSON.parse(body) as Schemas["CashMovementInput"];
      return `Chưa rõ ${names[kind]} ${formatMoney(amount)} đã được ghi hay chưa. Lý do: ${reason}.`;
    }
    case "countShift": {
      const { counted_cash } = JSON.parse(body) as Schemas["CashCountInput"];
      return `Chưa rõ lần đếm ${formatMoney(counted_cash)} đã được ghi hay chưa.`;
    }
    case "closeShift":
      return "Chưa rõ đã chốt ca hay chưa.";
  }
}

/** Vì sao chưa rõ, và làm gì tiếp. `problem` là null khi vừa mở lại app. */
export function adviseResend(operation: Operation, problem: Pick<ApiError, "code" | "message"> | null): string {
  if (operation === "countShift" && problem?.code === "unavailable") {
    return "Máy chủ đang bận, thường vì các máy khác đang bán. Hãy ngừng bán ở các máy đó rồi gửi lại.";
  }
  return [problem?.message, "Gửi lại sẽ không bị ghi hai lần."].filter(Boolean).join(" ");
}
