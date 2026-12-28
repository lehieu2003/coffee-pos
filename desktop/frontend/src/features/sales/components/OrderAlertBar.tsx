import { CaretRightIcon } from "@phosphor-icons/react/dist/csr/CaretRight";
import { WarningCircleIcon } from "@phosphor-icons/react/dist/csr/WarningCircle";
import { Glyph } from "@/shared/ui/Glyph";
import { ignoreHeld, takeFocus } from "@/shared/ui/press";

/** Nêu tên món có việc phải xem, ngay trên tổng tiền, vì dòng của nó có thể đang bị cuộn khuất. Bấm thì đến dòng đó. */
export function OrderAlertBar({ text, onShow }: { text: string; onShow: () => void }) {
  return (
    <div role="status" aria-label="Món cần xem" className="shrink-0">
      {text && (
        <button
          type="button"
          onKeyDown={ignoreHeld}
          onClick={(event) => {
            takeFocus(event);
            onShow();
          }}
          className="-outline-offset-2 flex min-h-44 w-full items-center gap-8 border-t border-line px-16 py-8 text-left text-warning transition-colors hover:bg-surface-hover active:bg-surface-pressed"
        >
          <Glyph icon={WarningCircleIcon} />
          <span className="min-w-0 grow font-semibold wrap-anywhere">{text}</span>
          <span className="sr-only">. Đến dòng này</span>
          <Glyph icon={CaretRightIcon} />
        </button>
      )}
    </div>
  );
}
