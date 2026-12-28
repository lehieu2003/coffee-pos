import { useState } from "react";
import { formatTime } from "@/shared/format/time";
import { Confirm } from "@/shared/ui/Confirm";
import { Detail } from "@/shared/ui/Detail";
import { Empty } from "@/shared/ui/Empty";
import type { HeldCart } from "../cart";
import { countItems } from "../model/orderLines";
import { HeldRow } from "./HeldRow";

interface HeldListProps {
  held: readonly HeldCart[];
  onResume: (id: string) => void;
  onDrop: (id: string) => void;
  onClose: () => void;
}

/** Các đơn lưu chờ của máy này, cũ nhất trước. */
export function HeldList({ held, onResume, onDrop, onClose }: HeldListProps) {
  const [dropping, setDropping] = useState<HeldCart | null>(null);
  const count = dropping ? countItems(dropping.lines) : 0;
  return (
    <Detail title="Đơn lưu chờ" onClose={onClose}>
      {held.length === 0 ? (
        <Empty text="Không có đơn lưu chờ" />
      ) : (
        <ul aria-label="Các đơn lưu chờ" className="flex flex-col gap-12">
          {held.map((each) => (
            <li key={each.id} className="flex items-center gap-8">
              <HeldRow held={each} onResume={() => onResume(each.id)} onDrop={() => setDropping(each)} />
            </li>
          ))}
        </ul>
      )}
      <Confirm
        open={dropping !== null}
        title={`Xóa đơn lưu chờ lúc ${dropping ? formatTime(dropping.at) : ""}?`}
        message={`${dropping?.note ? `${dropping.note}: ` : ""}${count} món trong đơn này sẽ mất.`}
        action="Xóa đơn"
        dangerous
        onConfirm={() => {
          if (dropping) onDrop(dropping.id);
          setDropping(null);
        }}
        onCancel={() => setDropping(null)}
      />
    </Detail>
  );
}
