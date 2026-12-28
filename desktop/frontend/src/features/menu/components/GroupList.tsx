import { PencilSimpleIcon } from "@phosphor-icons/react/dist/csr/PencilSimple";
import { IconButton } from "@/shared/ui/IconButton";
import { Status } from "@/shared/ui/Status";
import { formatMoney } from "@/shared/format/money";
import { Availability } from "./Availability";
import { type Group, selectRule } from "../model/menu";
import type { Stock } from "../api/useStock";

interface GroupListProps {
  groups: Group[];
  stock: Stock;
  /** Không nêu khi người dùng không được sửa menu. */
  onEdit?: (group: Group) => void;
  /** Nút sửa của từng nhóm, để trả focus về đó. */
  control: (id: string) => (element: HTMLButtonElement | null) => void;
}

/** Các nhóm tùy chọn và những tùy chọn còn dùng của từng nhóm. */
export function GroupList({ groups, stock, onEdit, control }: GroupListProps) {
  return (
    <div className="flex min-h-0 w-full max-w-list grow flex-col">
      {/* Tiêu đề cột nói công tắc bên dưới để làm gì; trình đọc màn hình đã có nhãn đầy đủ ở từng công tắc. */}
      <div aria-hidden className="flex min-h-44 shrink-0 items-center gap-12 px-12 font-semibold text-muted">
        <span className="min-w-0 grow">Tùy chọn</span>
        <span>Giá thêm</span>
        <span className="w-column shrink-0">Hết hàng</span>
      </div>
      <ul
        aria-label="Danh sách nhóm tùy chọn"
        // Người chỉ được xem không có gì để Tab tới, nên phải cuộn được bằng phím từ chính danh sách.
        // oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex
        tabIndex={0}
        className="-outline-offset-2 min-h-0 grow overflow-y-auto"
      >
        {groups.map((group) => (
          <li key={group.id} className="border-t border-line pb-8">
            <div className="flex items-center gap-12 px-12 py-8">
              <div className="flex min-w-0 grow flex-col items-start gap-4">
                <h2 className="max-w-full text-heading font-semibold wrap-break-word">{group.name}</h2>
                <p className="text-small text-muted">{selectRule(group)}</p>
                {!group.active && <Status tone="neutral">Ngừng dùng</Status>}
              </div>
              {onEdit && (
                <IconButton
                  icon={PencilSimpleIcon}
                  label={`Sửa nhóm ${group.name}`}
                  onClick={() => onEdit(group)}
                  ref={control(group.id)}
                />
              )}
            </div>
            <ul aria-label={group.name}>
              {group.modifiers
                .filter((option) => option.active)
                .map((option) => (
                  <li key={option.id} className="flex min-h-48 items-center gap-12 py-4 pr-12 pl-24">
                    <span className="min-w-0 grow wrap-break-word">{option.name}</span>
                    <span className="digits shrink-0">{formatMoney(option.price)}</span>
                    <div className="w-column shrink-0">
                      <Availability kind="modifiers" item={option} stock={stock} />
                    </div>
                  </li>
                ))}
            </ul>
          </li>
        ))}
      </ul>
    </div>
  );
}
