import * as Base from "@radix-ui/react-dialog";
import { type ReactNode, type RefObject, useEffect, useRef } from "react";
import { useTypingPause } from "@/shared/hooks/useTypingPause";

interface DialogProps {
  open: boolean;
  title: string;
  /** Câu nói điều sẽ xảy ra, đọc cùng tiêu đề. */
  message?: string;
  /** Người dùng bấm Esc hoặc bấm ra ngoài. Không nêu thì hộp không đóng được bằng hai cách đó. */
  onClose?: () => void;
  /** Phần tử nhận focus khi mở; mặc định là phần tử đầu tiên. */
  first?: RefObject<HTMLElement | null>;
  /** Hộp hỏi lại trước một việc, thay vì hộp thoại thường. */
  alert?: boolean;
  /**
   * Nằm trên mọi hộp thoại khác, và tự hiện nên chờ người dùng ngừng gõ rồi mới đưa focus vào `first`. Chỉ dành cho hộp
   * đăng nhập lại.
   */
  above?: boolean;
  children: ReactNode;
}

/** Hộp thoại giữ focus bên trong, và trả focus về chỗ cũ khi đóng. */
export function Dialog({ open, title, message, onClose, first, alert, above, children }: DialogProps) {
  const before = useRef<Element | null>(null);
  useEffect(() => {
    // Hộp giữ focus đến khi đóng hẳn. Phần dưới hộp xin focus trong lúc đó, như ô đầu tiên của form vừa mở vì câu trả
    // lời trong hộp, thì đóng xong focus về đấy.
    const listen = (event: FocusEvent) => {
      const target = event.type === "focusout" ? event.relatedTarget : event.target;
      if (target instanceof Element && !target.closest("[data-dialog]")) before.current = target;
    };
    // Ở giai đoạn capture của window, trước khi Radix kéo focus về hộp.
    window.addEventListener("focusin", listen, true);
    window.addEventListener("focusout", listen, true);
    return () => {
      window.removeEventListener("focusin", listen, true);
      window.removeEventListener("focusout", listen, true);
    };
  }, []);
  const hold = useTypingPause();
  const layer = above ? "z-relogin" : "z-dialog";
  return (
    <Base.Root open={open} onOpenChange={(next) => !next && onClose?.()}>
      <Base.Portal>
        <Base.Overlay className={`appear fixed inset-0 bg-scrim ${layer}`} />
        <div className={`pointer-events-none fixed inset-0 flex items-center justify-center p-24 ${layer}`}>
          <Base.Content
            data-dialog
            role={alert ? "alertdialog" : "dialog"}
            aria-modal
            {...(message ? {} : { "aria-describedby": undefined })}
            onOpenAutoFocus={(event) => {
              const next = first?.current ?? null;
              const held = above && event.currentTarget instanceof HTMLElement && hold(event.currentTarget, next);
              if (held || next) event.preventDefault();
              if (!held) next?.focus();
            }}
            onCloseAutoFocus={(event) => {
              event.preventDefault();
              // Chỗ cũ không còn, như khi màn vừa đóng, thì về nội dung chính.
              const back = before.current?.isConnected ? before.current : document.querySelector("main");
              if (back instanceof HTMLElement) back.focus();
            }}
            // Phím đang giữ đã làm việc của nó, như mở chính hộp này.
            onEscapeKeyDown={(event) => (event.repeat || !onClose) && event.preventDefault()}
            onPointerDownOutside={(event) => !onClose && event.preventDefault()}
            onInteractOutside={(event) => !onClose && event.preventDefault()}
            className="appear pointer-events-auto flex max-h-full w-dialog flex-col gap-16 overflow-y-auto rounded-card border border-line bg-page p-24"
          >
            <Base.Title className="text-heading font-semibold wrap-break-word">{title}</Base.Title>
            {message && <Base.Description>{message}</Base.Description>}
            {children}
          </Base.Content>
        </div>
      </Base.Portal>
    </Base.Root>
  );
}
