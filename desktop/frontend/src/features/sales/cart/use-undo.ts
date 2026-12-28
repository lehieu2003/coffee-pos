import { useMemo, useState } from "react";
import type { CartLine } from "./data";
import type { CartError } from "./errors";
import { type Cart, useCart } from "./use-cart";

export interface UndoCart extends Cart {
  /** Dòng vừa bị bỏ và chỗ cũ của nó, đến khi hoàn tác, thôi nhắc hoặc sang đơn khác. */
  removed: { line: CartLine; at: number } | null;
  /** Đưa dòng đó về đúng chỗ. */
  undo(): CartError | null;
  /** Thôi nhắc: không hoàn tác được nữa. */
  forget(): void;
  /** Tăng mỗi khi đơn được cất, xóa hay thay bằng đơn khác, tức là sang khách khác. */
  turn: number;
}

/** Giỏ nhớ dòng vừa bỏ để hoàn tác. */
export function useUndoCart(): UndoCart {
  const cart = useCart();
  const [removed, setRemoved] = useState<UndoCart["removed"]>(null);
  const [turn, setTurn] = useState(0);
  return useMemo(() => {
    const next = (refused: CartError | null) => {
      if (!refused) {
        setRemoved(null);
        setTurn((n) => n + 1);
      }
      return refused;
    };
    return {
      ...cart,
      turn,
      removed: cart.locked ? null : removed,
      remove: (id: string) => {
        const at = cart.lines.findIndex((l) => l.id === id);
        const line = cart.lines[at];
        const refused = cart.remove(id);
        if (!refused && line) setRemoved({ line, at });
        return refused;
      },
      undo: () => {
        const refused = removed && cart.restore(removed.line, removed.at);
        if (!refused) setRemoved(null);
        return refused;
      },
      forget: () => setRemoved(null),
      clear: () => next(cart.clear()),
      hold: (note: string) => next(cart.hold(note)),
      resume: (id: string) => next(cart.resume(id)),
    };
  }, [cart, removed, turn]);
}
