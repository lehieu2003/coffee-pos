import {
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
} from "react";

export interface Column<T> {
  title: string;
  /** Cột chiếm chỗ còn lại, hoặc rộng cố định. */
  size?: "fill" | "column";
  /** Số và tiền: căn phải. */
  end?: boolean;
  /** Bỏ cột khi bảng hẹp. */
  extra?: boolean;
  /** `tabIndex` dành cho nút trong ô: chỉ nút của hàng đang đứng nằm trong thứ tự Tab. */
  cell: (row: T, tabIndex: number | undefined) => ReactNode;
}

export interface TableHandle {
  /** Đưa focus đến hàng này, hoặc đến hàng đang đứng. Trả về false khi không có hàng đó. */
  focus: (key?: string) => boolean;
  /** Cuộn vừa đủ để thấy hàng này. */
  reveal: (key: string) => void;
}

interface TableProps<T> {
  label: string;
  columns: Column<T>[];
  /** Các hàng, chia nhóm khi có `title`. */
  groups: { title?: string; rows: T[] }[];
  rowKey: (row: T) => string;
  /** Tên của hàng cho trình đọc màn hình. */
  rowLabel: (row: T) => string;
  /** Hàng đang mở ở khung chi tiết. */
  selected?: string | null;
  /** Người dùng chọn một hàng. Không nêu thì bảng chỉ để xem. */
  onSelect?: (row: T) => void;
  /** Enter trên hàng đang mở: đưa focus vào khung chi tiết. */
  onEnter?: () => void;
  ref?: RefObject<TableHandle | null>;
}

const widths = { fill: "min-w-0 grow basis-0", column: "w-column shrink-0" };

const cellLook = <T,>({ size = "fill", end, extra }: Column<T>) =>
  `flex flex-col justify-center gap-4 ${widths[size]} ${end ? "items-end text-right digits" : "items-start"} ${extra ? "@max-narrow:hidden" : ""}`;

/**
 * Bảng có tiêu đề cột đứng yên, cuộn dọc. Chọn được hàng thì cả hàng bấm được; bảng là một điểm dừng của Tab, mũi tên
 * lên xuống chọn hàng kế, và Tab tiếp theo vào các nút của hàng đó.
 */
export function Table<T>(props: TableProps<T>) {
  const { label, columns, groups, rowKey, rowLabel, selected = null, onSelect, onEnter, ref } = props;
  const box = useRef<HTMLDivElement>(null);
  const rows = groups.flatMap((group) => group.rows);
  /** Hàng mà focus đứng gần nhất. */
  const [visited, setVisited] = useState<string | null>(null);
  const has = (key: string | null) => key !== null && rows.some((row) => rowKey(row) === key);
  const stop = has(selected) ? selected : has(visited) ? visited : rows[0] && rowKey(rows[0]);

  const find = (key: string | null | undefined) =>
    [...(box.current?.querySelectorAll<HTMLElement>("[data-row]") ?? [])].find(
      (element) => element.dataset.row === key,
    );
  useImperativeHandle(ref, () => ({
    focus(key = stop ?? undefined) {
      const element = find(key);
      element?.focus();
      return element !== undefined;
    },
    reveal: (key) => find(key)?.scrollIntoView({ block: "nearest" }),
  }));

  useEffect(() => {
    if (selected === null) return;
    const element = [...(box.current?.querySelectorAll<HTMLElement>("[data-row]") ?? [])].find(
      (row) => row.dataset.row === selected,
    );
    const { activeElement } = document;
    // Chọn bằng mũi tên hoặc sau hộp hỏi thì focus theo hàng; đang ở chỗ khác thì để yên.
    if (activeElement === document.body || box.current?.contains(activeElement)) element?.focus();
    element?.scrollIntoView({ block: "nearest" });
  }, [selected]);

  const press = (event: KeyboardEvent, row: T) => {
    // Phím bấm trong công tắc của hàng là của công tắc.
    if (event.target !== event.currentTarget || !onSelect) return;
    const at = rows.indexOf(row);
    const to = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: rows.length - 1 }[event.key];
    if (to !== undefined) {
      event.preventDefault();
      const next = rows[to];
      if (next !== undefined && next !== row) onSelect(next);
    } else if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      if (event.repeat) return;
      if (rowKey(row) !== selected) onSelect(row);
      else if (event.key === "Enter") onEnter?.();
    }
  };

  return (
    // Trong `Page` hẹp thì cả trang cuộn, nên bảng giữ đủ chiều cao thay vì co lại.
    <div className="@container flex min-h-0 w-full grow flex-col @max-split:shrink-0">
      <div
        ref={box}
        role={onSelect ? "grid" : "table"}
        aria-label={label}
        // Không hàng nào nhận focus thì phải cuộn được bằng phím từ chính bảng.
        tabIndex={onSelect ? undefined : 0}
        className="-outline-offset-2 min-h-0 grow overflow-y-auto"
      >
        <div role="rowgroup" className="sticky top-0 z-header border-b border-line bg-page">
          <div role="row" className="flex min-h-44 items-center gap-12 px-12 font-semibold text-muted">
            {columns.map((column) => (
              <div key={column.title} role="columnheader" className={cellLook(column)}>
                {column.title}
              </div>
            ))}
          </div>
        </div>
        {groups
          .filter((group) => group.rows.length > 0)
          .map((group) => (
            <div key={group.title ?? ""} role="rowgroup">
              {group.title && (
                <div role="row" className="border-b border-line bg-surface px-12 py-8 text-muted">
                  <div role={onSelect ? "gridcell" : "cell"} aria-colspan={columns.length}>
                    {group.title}
                  </div>
                </div>
              )}
              {group.rows.map((row) => {
                const key = rowKey(row);
                const tabIndex = onSelect && (key === stop ? 0 : -1);
                return (
                  <div
                    key={key}
                    role="row"
                    data-row={key}
                    aria-label={rowLabel(row)}
                    aria-selected={onSelect && key === selected}
                    tabIndex={tabIndex}
                    onFocus={onSelect && (() => setVisited(key))}
                    onKeyDown={onSelect && ((event) => press(event, row))}
                    onClick={
                      onSelect &&
                      ((event) => {
                        if (event.target instanceof Element && event.target.closest("button")) return;
                        event.currentTarget.focus();
                        if (key !== selected) onSelect(row);
                      })
                    }
                    className={`-outline-offset-2 flex min-h-48 items-center gap-12 border-b border-line px-12 py-4 ${onSelect ? "transition-colors hover:bg-surface-hover active:bg-surface-pressed aria-selected:bg-accent-tint" : ""}`}
                  >
                    {columns.map((column) => (
                      <div key={column.title} role={onSelect ? "gridcell" : "cell"} className={cellLook(column)}>
                        {column.cell(row, tabIndex)}
                      </div>
                    ))}
                  </div>
                );
              })}
            </div>
          ))}
      </div>
    </div>
  );
}
