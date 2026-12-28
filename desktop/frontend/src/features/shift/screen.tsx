import { CashRegisterIcon } from "@phosphor-icons/react/dist/csr/CashRegister";
import { useState } from "react";
import type { Screen } from "@/platform/screen";
import { useSession } from "@/platform/session";
import { askUnsaved } from "@/platform/unsaved";
import { useReturnFocus } from "@/shared/hooks/useReturnFocus";
import { Tabs } from "@/shared/ui/Tabs";
import { Current } from "./Current";
import { History } from "./History";

const parts = [
  { id: "current", label: "Ca hiện tại" },
  { id: "history", label: "Lịch sử ca" },
];

/** Màn ca làm việc và két tiền. Người có quyền xem mọi ca thì có thêm phần lịch sử. */
export function ShiftScreen() {
  const { can } = useSession();
  const [part, setPart] = useState("current");
  // Mỗi phần tự dựng hàng tab trong trang của nó, nên đổi phần thì phải đưa focus về tab vừa chọn.
  const returnFocus = useReturnFocus<string>(
    () => true,
    (id) => document.getElementById(`tab-${id}`)?.focus(),
  );
  if (!can("shifts.read")) return <Current tabs={null} />;
  const change = (next: string) =>
    askUnsaved(() => {
      setPart(next);
      returnFocus(next);
    });
  const tabs = <Tabs label="Phần của màn Ca" tabs={parts} value={part} onChange={change} />;
  return part === "history" ? <History tabs={tabs} /> : <Current tabs={tabs} />;
}

export default {
  id: "shift",
  title: "Ca và két tiền",
  permission: "shifts.operate",
  order: 30,
  icon: CashRegisterIcon,
  component: ShiftScreen,
} satisfies Screen;
