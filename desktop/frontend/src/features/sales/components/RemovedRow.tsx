import { useEffect, useEffectEvent, useState } from "react";
import { Secondary } from "@/shared/ui/Button";

/** Dài hơn lời báo thường, vì có việc để bấm. */
const shownFor = 8000;

interface RemovedRowProps {
  name: string;
  onUndo: () => void;
  onExpire: () => void;
}

/** Giữ chỗ của dòng vừa bỏ, để dòng kế không trượt vào dưới ngón tay. Tự hết sau vài giây, trừ khi đang giữ bàn phím. */
export function RemovedRow({ name, onUndo, onExpire }: RemovedRowProps) {
  const [focused, setFocused] = useState(false);
  const expire = useEffectEvent(onExpire);
  useEffect(() => {
    if (focused) return;
    const timer = setTimeout(() => expire(), shownFor);
    return () => clearTimeout(timer);
  }, [focused]);
  return (
    <div
      className="flex min-h-64 w-full items-center gap-8 pl-4"
      onFocus={() => setFocused(true)}
      onBlur={() => setFocused(false)}
    >
      <p className="min-w-0 grow text-muted wrap-anywhere">Đã bỏ {name}</p>
      <Secondary label="Hoàn tác" name={`Hoàn tác bỏ ${name}`} onClick={onUndo} />
    </div>
  );
}
