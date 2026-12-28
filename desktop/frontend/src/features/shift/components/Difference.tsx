import { CheckCircleIcon } from "@phosphor-icons/react/dist/csr/CheckCircle";
import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { Notice } from "@/shared/ui/Notice";
import { describeDifference } from "../model/shift";

/** Kết quả của lần đếm cuối cùng, chữ lớn. */
export function Difference({ value }: { value: number }) {
  const { text, tone } = describeDifference(value);
  return (
    <Notice tone={tone} icon={value === 0 ? CheckCircleIcon : WarningCircleIcon}>
      <span className="text-title font-bold">{text}</span>
    </Notice>
  );
}
