import { useState } from "react";
import { type Role, roles } from "../model/roles";
import { cleanName } from "../model/checks";
import { applyEdits, type RoleEdits, type Staff } from "../model/staff";

/** Phần người dùng đã sửa; phần chưa sửa không có ở đây. */
interface Draft {
  name: string | null;
  roles: Partial<Record<Role, boolean>>;
}

/** Bỏ phần giống `person`, để trường đó lại đi theo dữ liệu mới. */
function prune({ name, roles: touched }: Draft, person: Staff): Draft {
  const kept = Object.entries(touched).filter(([role, on]) => on !== person.roles.includes(role as Role));
  return {
    name: name !== null && cleanName(name) === cleanName(person.display_name) ? null : name,
    roles: Object.fromEntries(kept),
  };
}

/**
 * Nội dung đang sửa của `person`. Chỉ phần đã sửa được giữ riêng, nên khi danh sách tải lại, trường chưa sửa theo giá trị
 * mới. Giữ giá trị cũ thì nó thành "đã sửa", và lần lưu sau ghi đè thay đổi của người khác.
 */
export function useDraft(person: Staff) {
  const [seen, setSeen] = useState(person);
  const [draft, setDraft] = useState<Draft>({ name: null, roles: {} });
  if (seen !== person) {
    setSeen(person);
    setDraft(prune(prune(draft, seen), person));
  }
  const edited = prune(draft, person);
  const pick = (on: boolean) => roles.map(({ id }) => id).filter((id) => edited.roles[id] === on);
  const edits: RoleEdits = { add: pick(true), remove: pick(false) };
  return {
    name: draft.name ?? person.display_name,
    setName: (name: string) => setDraft((now) => ({ ...now, name })),
    chosen: applyEdits(edits, person.roles),
    setRole: (role: Role, on: boolean) => setDraft((now) => ({ ...now, roles: { ...now.roles, [role]: on } })),
    /** Nội dung cần gửi, chỉ gồm trường đã sửa. */
    body: edited.name === null ? {} : { display_name: cleanName(edited.name) },
    edits,
    dirty: edited.name !== null || edits.add.length + edits.remove.length > 0,
  };
}
