import { api, ok } from "@/platform/api";
import { useChanges } from "@/platform/changes";
import { useList } from "@/platform/useList";
import type { Situation } from "../model/collectLock";
import { salesKeys } from "./queryKeys";

const states = { OPEN: "open", COUNTING: "counting", CLOSED: "none" } as const;

/** Tình trạng ca, để biết thu tiền được không. `allowed` là người dùng được xem ca. */
export function useShift(allowed: boolean): Situation["shift"] {
  const { data, failure } = useList([...salesKeys.shift, allowed], async (signal) =>
    allowed ? await ok(api.GET("/v1/shifts/current", { signal })) : null,
  );
  useChanges({ shifts: salesKeys.shift });
  if (!allowed || failure) return "unknown";
  if (!data) return "loading";
  return data.shift ? states[data.shift.status] : "none";
}
