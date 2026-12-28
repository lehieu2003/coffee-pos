import type { Icon } from "@phosphor-icons/react/dist/lib/types";
import type { ReactNode } from "react";
import { Glyph } from "./Glyph";
import { type Tone, tones } from "./tones";

interface NoticeProps {
  tone: Tone;
  icon: Icon | null;
  /** Lỗi vừa xảy ra, đọc ngay cho người dùng trình đọc màn hình. */
  alert?: boolean;
  children: ReactNode;
}

/** Một dòng báo tình trạng kèm biểu tượng, chiếm hết bề ngang. */
export function Notice({ tone, icon, alert, children }: NoticeProps) {
  return (
    <div
      role={alert ? "alert" : "status"}
      className={`flex min-h-44 w-full items-center gap-8 rounded-control p-8 font-medium ${tones[tone]}`}
    >
      {icon && <Glyph icon={icon} />}
      <span className="min-w-0 grow wrap-break-word">{children}</span>
    </div>
  );
}
