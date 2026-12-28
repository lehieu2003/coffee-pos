import { useRef } from "react";
import { api, ok } from "@/platform/api";
import { useList } from "@/platform/useList";
import { logout, refreshSession, useSession } from "@/platform/session";
import { putStaff, type Staff } from "../model/staff";
import { staffKeys } from "./queryKeys";
import { changePassword, createStaff, resetPassword } from "./saveStaff";
import { patchStaff, updateStaff } from "./updateStaff";

/** Danh sách nhân viên. `step` là số thứ tự của lần tải đã cho danh sách đang hiện. */
export function useStaff() {
  const steps = useRef(0);
  const list = useList(staffKeys.all, async (signal) => {
    const step = ++steps.current;
    const { staff } = await ok(api.GET("/v1/staff", { signal }));
    return { staff, step };
  });
  const { change, reload } = list;
  const me = useSession().staff?.id;
  return {
    ...list,
    /** ID của người đang dùng app. */
    me,
    /** Các việc ghi. */
    send: { create: createStaff, update: updateStaff, patch: patchStaff, resetPassword, changePassword },
    /** Đọc lại tên và quyền của người đang dùng. */
    refreshMe: refreshSession,
    logout,
    data: list.data?.staff,
    step: list.data?.step ?? 0,
    /** Số thứ tự của lần tải gần nhất đã bắt đầu. Danh sách có `step` lớn hơn số này là được đọc sau lúc hỏi. */
    lastStep: () => steps.current,
    peek: () => list.peek()?.staff,
    /** Đưa người vừa lưu vào danh sách đang hiện, rồi đọc lại từ server. */
    saved: (person: Staff) => {
      change(({ staff, step }) => ({ staff: putStaff(staff, person), step }));
      reload();
    },
  };
}

export type StaffData = ReturnType<typeof useStaff>;
