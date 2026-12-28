import { StorefrontIcon } from "@phosphor-icons/react/dist/csr/Storefront";
import { type ComponentType, useCallback, useMemo, useRef, useState } from "react";
import type { Screen } from "@/platform/screen";
import { useSession } from "@/platform/session";
import { useUnsaved } from "@/platform/unsaved";
import { useOpenScreen } from "@/platform/useOpenScreen";
import { useRescueFocus } from "@/shared/hooks/useRescueFocus";
import { useReturnFocus } from "@/shared/hooks/useReturnFocus";
import { toast } from "@/shared/ui/toast";
import { useCatalog } from "./api/useCatalog";
import { useQuote } from "./api/useQuote";
import { useShift } from "./api/useShift";
import { CartError, useUndoCart } from "./cart";
import { OrderPane } from "./components/OrderPane";
import { ProductArea } from "./components/ProductArea";
import { type Panel, SidePanel } from "./components/SidePanel";
import { useRepeatGuard } from "./components/useRepeatGuard";
import { useShortcuts } from "./components/useShortcuts";
import { type Item, needsChoice } from "./model/catalog";
import { startChoice, toCartItem } from "./model/choice";
import { collectLock } from "./model/collectLock";
import { countByProduct, namesOf, orderLines } from "./model/orderLines";
import type { Quote } from "./model/quote";

/** Phần thu tiền, thay chỗ cả màn trong lúc mở. */
export interface CheckoutProps {
  /** Báo giá thu ngân vừa thấy; nó không đổi trong lúc thu. Giá đổi thì `createOrder` trả `total_changed`. */
  quote: Quote;
  /** Đã xong hoặc quay lại: màn bán hàng hiện lại và báo giá lại. */
  onDone: () => void;
}

const refuse = (message: string) => toast(message, { error: true });

/** Màn bán hàng. Không có `Checkout` thì nút thu tiền khóa. */
export function SalesScreen({ Checkout }: { Checkout?: ComponentType<CheckoutProps> }) {
  const { can, online } = useSession();
  const openScreen = useOpenScreen();
  const cart = useUndoCart();
  const { lines, locked, status, add } = cart;
  const menu = useCatalog(can("menu.read"));
  const { catalog } = menu;
  const shift = useShift(can("shifts.operate"));
  const inputs = useMemo(() => cart.input(0).lines, [cart]);
  const quote = useQuote(inputs, cart.turn);
  const [panel, setPanel] = useState<Panel | null>(null);
  const [collecting, setCollecting] = useState<Quote | null>(null);
  useUnsaved(
    cart.unsaved && {
      title: "Rời đi khi đơn chưa ghi được xuống máy?",
      message: "Chuyển màn thì đơn vẫn còn, nhưng đóng app thì các món vừa nhập sẽ mất.",
      action: "Vẫn rời đi",
    },
  );

  /** Khung vừa đóng để lộ đơn: bấm đúp "Lưu" không được rơi vào "Thu tiền" ở cùng chỗ. */
  const closed = useRepeatGuard(false);
  const searchRef = useRef<HTMLInputElement>(null);
  const opener = useRef<Element | null>(null);
  useRescueFocus(collecting === null);
  const returnFocus = useReturnFocus<Element | null>(
    () => true,
    (target) => {
      if (target instanceof HTMLElement && target.isConnected) target.focus();
      // Nút đã mở khung có thể vừa bị khóa hoặc biến mất.
      if (document.activeElement === document.body) document.querySelector("main")?.focus();
    },
  );
  const show = useCallback((next: Panel) => {
    opener.current = document.activeElement;
    setPanel(next);
  }, []);
  const close = () => {
    setPanel(null);
    closed.mark();
    returnFocus(opener.current);
  };

  const pick = useCallback(
    (item: Item) => {
      const code = status === "ready" ? locked : "not_ready";
      if (code) return refuse(new CartError(code).message);
      if (needsChoice(item)) return show({ kind: "pick", item, line: null });
      const chosen = toCartItem(item, startChoice(item));
      const refused = chosen && add(chosen);
      if (refused) refuse(refused.message);
      // Đơn phải hiện ra để thấy món vừa thêm.
      setPanel((now) => (now?.kind === "held" ? null : now));
    },
    [status, locked, add, show],
  );

  const rows = useMemo(
    () =>
      orderLines(lines, {
        catalog,
        inputs,
        priced: quote.lines,
        refused: quote.failure && { line: quote.failedLine, message: quote.failure.message },
      }),
    [lines, catalog, inputs, quote.lines, quote.failure, quote.failedLine],
  );
  const counts = useMemo(() => countByProduct(lines), [lines]);
  const lock = collectLock({
    cart: { ...cart, lines: lines.length },
    online,
    shift,
    problem: rows.some((row) => row.problem),
    quote: quote.state,
    checkout: Checkout !== undefined,
  });
  const collect = () => {
    if (lock || panel || collecting) return;
    cart.forget();
    setCollecting(quote.quote);
  };
  useShortcuts({
    onSearch: () => {
      searchRef.current?.focus();
      // Chữ đã tìm lần trước được gõ đè.
      searchRef.current?.select();
    },
    onCollect: collect,
  });

  if (collecting && Checkout) {
    return (
      <Checkout
        quote={collecting}
        onDone={() => {
          setCollecting(null);
          if (lines.length > 0) quote.reload();
        }}
      />
    );
  }

  return (
    <div className="@container h-full w-full">
      <div className="flex h-full @max-split:block @max-split:overflow-y-auto">
        <h1 className="sr-only">Bán hàng</h1>
        <ProductArea
          menu={menu}
          allowed={can("menu.read")}
          covered={panel !== null}
          counts={counts}
          onPick={pick}
          searchRef={searchRef}
        />
        <div className="flex w-order shrink-0 border-l border-line @wide:w-detail @max-split:w-full @max-split:border-l-0">
          {/* Khung chọn món che đơn mà không bỏ nó, để đơn còn chỗ cuộn và nút nhận lại được focus. */}
          {/* oxlint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions -- Chỉ chặn lần bấm dư. */}
          <div
            hidden={panel !== null}
            onClickCapture={(event) => {
              // Phím bấm nút thì detail là 0, và phím giữ đã có ignoreHeld.
              if (event.detail > 0 && closed.repeated()) event.stopPropagation();
            }}
            className="w-full min-w-0"
          >
            <OrderPane
              cart={cart}
              rows={rows}
              removedName={cart.removed ? namesOf(cart.removed.line, catalog).name : ""}
              onEdit={(id) => {
                const item = catalog?.items.get(lines.find((l) => l.id === id)?.product_id ?? "");
                if (item) show({ kind: "pick", item, line: id });
              }}
              onShowHeld={() => show({ kind: "held" })}
              onLookUp={openScreen("orders", "orders.read")}
              onRefused={refuse}
              total={quote.quote?.total ?? null}
              lock={lock}
              failure={quote.failure?.message ?? ""}
              retrying={quote.retrying}
              onRetry={quote.retry}
              onCollect={collect}
              onOpenShift={openScreen("shift", "shifts.operate")}
            />
          </div>
          {panel && <SidePanel panel={panel} catalog={catalog} cart={cart} onRefused={refuse} onClose={close} />}
        </div>
      </div>
    </div>
  );
}

export default {
  id: "sales",
  title: "Bán hàng",
  permission: "orders.sell",
  order: 10,
  icon: StorefrontIcon,
  // Task 7 nối phần thu tiền vào đây: component: () => <SalesScreen Checkout={Checkout} />
  component: SalesScreen,
} satisfies Screen;
