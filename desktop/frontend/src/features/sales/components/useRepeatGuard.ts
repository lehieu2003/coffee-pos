import { useMemo, useRef } from "react";

/** Hai lần bấm cách nhau ít hơn thế này là bấm đúp hay bấm dồn, chưa phải một ý mới. */
const rest = 500;

export interface RepeatGuard {
  /** Vừa xảy ra việc làm một nút khác nằm dưới ngón tay. */
  mark: () => void;
  /** Lần bấm này còn thuộc loạt bấm trước, nên phải bỏ qua. */
  repeated: () => boolean;
}

/** Bỏ qua phần còn lại của một loạt bấm. `extend` thì mỗi lần bấm bị bỏ qua lại tính giờ từ đầu, đến khi ngừng tay. */
export function useRepeatGuard(extend: boolean): RepeatGuard {
  const until = useRef(0);
  return useMemo(() => {
    const mark = () => {
      until.current = performance.now() + rest;
    };
    return {
      mark,
      repeated: () => {
        const repeated = performance.now() < until.current;
        if (repeated && extend) mark();
        return repeated;
      },
    };
  }, [extend]);
}
