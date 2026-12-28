import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { api, ok, type Schemas } from "@/platform/api";
import { ApiError, isUnclear } from "@/platform/errors";
import { useSession } from "@/platform/session";
import type { Situation } from "../model/collectLock";
import { failedLine, type PricedLine, type Quote, remember } from "../model/quote";
import { salesKeys } from "./queryKeys";

/** Thời gian chờ trước khi tự hỏi lại sau khi server lỗi. */
const askAgain = 5000;

interface Answer {
  /** null khi server không báo giá được. */
  quote: Quote | null;
  failure: ApiError | null;
  /** Tiền từng dòng của báo giá này, hoặc của báo giá trước khi lần này lỗi. */
  lines: PricedLine[];
}

/**
 * Báo giá cho `lines`. Đổi giỏ là đổi khóa truy vấn, nên báo giá của giỏ cũ bị hủy và không bao giờ hiện thành tổng của
 * giỏ mới. `turn` đổi khi sang đơn của khách khác. Lỗi được trả về như một câu trả lời, để lần tự hỏi lại không làm lời báo nhấp nháy.
 */
export function useQuote(lines: Schemas["OrderLineInput"][], turn: number) {
  const { online } = useSession();
  const [asked, setAsked] = useState(false);
  const seen = useRef(new Map<string, number>());
  const last = useRef<PricedLine[]>([]);
  const empty = lines.length === 0;
  /** Khách mà `seen` và `last` thuộc về; đơn trống thì chưa có ai. */
  const customer = empty ? null : turn;
  const known = useRef(customer);
  useEffect(() => {
    if (known.current === customer) return;
    known.current = customer;
    // Đơn của khách sau thì không so với giá đã nói với khách trước.
    seen.current.clear();
    last.current = [];
  }, [customer]);

  const { data, isPlaceholderData, isFetching, refetch } = useQuery({
    queryKey: salesKeys.quote(lines, turn),
    queryFn: async ({ signal }): Promise<Answer> => {
      try {
        const quote = await ok(api.POST("/v1/orders/quote", { body: { lines }, signal }));
        const priced = quote.lines.flatMap(({ unit_price, total }, i) => {
          const input = lines[i];
          return input ? [{ input, unit_price, total }] : [];
        });
        last.current = remember(seen.current, priced);
        return { quote, failure: null, lines: last.current };
      } catch (err) {
        if (signal.aborted || !(err instanceof ApiError)) throw err;
        return { quote: null, failure: err, lines: last.current };
      }
    },
    enabled: !empty,
    placeholderData: (before, query) => (query?.queryKey.at(-1) === turn ? before : undefined),
    gcTime: 0,
    refetchInterval: ({ state }) => online && isUnclear(state.data?.failure) && askAgain,
    refetchIntervalInBackground: true,
  });

  const reload = () => void refetch();
  const current = empty || isPlaceholderData ? undefined : data;
  const failure = current?.failure ?? null;
  const state: Situation["quote"] = failure ? "failed" : current && !isFetching ? "ready" : "quoting";
  return {
    state,
    /** Báo giá của đúng giỏ đang có, hoặc null. */
    quote: current?.quote ?? null,
    /** Lỗi của lần báo giá gần nhất, và số thứ tự của dòng mà nó nói đến. */
    failure,
    failedLine: failedLine(failure?.field),
    lines: empty ? [] : (data?.lines ?? []),
    /** Người dùng đã bấm "Tính lại" và đang chờ. */
    retrying: asked,
    retry: () => {
      setAsked(true);
      void refetch().finally(() => setAsked(false));
    },
    reload,
  };
}
