import { useMutation } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { toast } from "@/shared/ui/Toasts";
import { api, ok, type Schemas } from "@/platform/api";
import { useList } from "@/platform/useList";
import { can, useSession } from "@/platform/session";
import type { Menu } from "../model/menu";

/** Món hoặc tùy chọn có công tắc hết hàng. */
export interface Stocked {
  id: string;
  name: string;
  sold_out: boolean;
}

type Kind = "products" | "modifiers";

const send: Record<Kind, (id: string, body: Schemas["Availability"]) => Promise<{ sold_out: boolean }>> = {
  products: (id, body) => ok(api.PATCH("/v1/products/{id}/availability", { params: { path: { id } }, body })),
  modifiers: (id, body) => ok(api.PATCH("/v1/modifiers/{id}/availability", { params: { path: { id } }, body })),
};

/**
 * Menu và trạng thái hết hàng. Các việc được đếm theo thứ tự: menu nhớ bước mà nó bắt đầu được đọc, và công tắc được
 * server xác nhận sau bước đó thì thắng menu. Nhờ vậy một lần tải chậm không tự bật tắt công tắc.
 */
export function useMenu() {
  const steps = useRef(0);
  const list = useList(["menu"], async (signal) => {
    const step = ++steps.current;
    const query = { include_inactive: can("menu.manage") };
    const menu: Menu = await ok(api.GET("/v1/menu", { params: { query }, signal }));
    return { menu, step };
  });
  const { change, reload } = list;

  const { can: allowed } = useSession();
  const manage = allowed("menu.manage");
  // Quyền đổi thì menu cần đọc cũng khác.
  const loadedAs = useRef(manage);
  useEffect(() => {
    if (loadedAs.current === manage) return;
    loadedAs.current = manage;
    reload();
  });

  return {
    ...list,
    data: list.data?.menu,
    fetchLatest: async () => (await list.fetchLatest()).menu,
    peek: () => list.peek()?.menu,
    /** Đưa kết quả vừa lưu vào menu đang hiện, rồi đọc lại từ server. */
    saved: (edit: (menu: Menu) => Menu) => {
      change(({ menu, step }) => ({ menu: edit(menu), step }));
      reload();
    },
    stock: useStock(list.data?.step ?? 0, () => ++steps.current, list.recover),
  };
}

function useStock(loaded: number, nextStep: () => number, recover: (err: Error) => void) {
  /** Trạng thái người dùng vừa chọn, trong lúc chờ server. */
  const [taps, setTaps] = useState<Record<string, boolean>>({});
  /** Trạng thái server xác nhận, và bước xác nhận. */
  const [settled, setSettled] = useState<Record<string, { step: number; sold_out: boolean }>>({});
  const wanted = useRef(new Map<string, boolean>());
  const { mutateAsync } = useMutation({
    mutationFn: ({ kind, id, sold_out }: { kind: Kind; id: string; sold_out: boolean }) => send[kind](id, { sold_out }),
  });

  const isSoldOut = ({ id, sold_out }: Stocked): boolean => {
    const last = settled[id];
    return taps[id] ?? (last && last.step > loaded ? last.sold_out : sold_out);
  };

  /**
   * Đổi công tắc ngay rồi mới gửi. Mỗi mục chỉ có một yêu cầu đang chạy: bấm thêm trong lúc chờ thì trạng thái cuối
   * cùng được gửi sau, để hai yêu cầu không đến server ngược thứ tự.
   */
  const setSoldOut = async (kind: Kind, { id, name }: Stocked, want: boolean) => {
    const sending = wanted.current.has(id);
    wanted.current.set(id, want);
    setTaps((now) => ({ ...now, [id]: want }));
    if (sending) return;
    const finish = () => {
      wanted.current.delete(id);
      setTaps((now) => Object.fromEntries(Object.entries(now).filter(([key]) => key !== id)));
    };
    for (let sent = want; ; sent = wanted.current.get(id) ?? sent) {
      try {
        // oxlint-disable-next-line no-await-in-loop -- Lần sau chỉ được gửi khi lần trước đã xong.
        const { sold_out } = await mutateAsync({ kind, id, sold_out: sent });
        const step = nextStep();
        setSettled((now) => ({ ...now, [id]: { step, sold_out } }));
      } catch (err) {
        finish();
        toast(`Chưa đổi được ${name}`, { description: (err as Error).message, error: true });
        // Không rõ server đã ghi chưa, hoặc mục này vừa bị người khác đổi: đọc lại mới biết.
        recover(err as Error);
        return;
      }
      if (wanted.current.get(id) === sent) {
        finish();
        return;
      }
    }
  };

  return { isSoldOut, setSoldOut };
}

export type MenuData = ReturnType<typeof useMenu>;
export type Stock = MenuData["stock"];
