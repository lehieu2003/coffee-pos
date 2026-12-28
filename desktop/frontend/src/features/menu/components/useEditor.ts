import { type MutationKey, useMutation } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { toast } from "@/shared/ui/toast";
import { ApiError, isUnclear } from "@/platform/errors";
import { type Check, useForm } from "@/shared/hooks/useForm";
import { leavingWhileSaving, useUnsaved } from "@/platform/unsaved";
import type { Menu } from "../model/menu";
import type { MenuData } from "../api/useMenu";

/** Điều mà màn hình đưa cho form đang mở. `T` là mục đang sửa. */
export interface EditorProps<T> {
  /** Mục đang sửa, null khi thêm mới. */
  item: T | null;
  menu: Menu;
  data: MenuData;
  /** Khóa của việc lưu và tải bản mới, xem `usePanel`. */
  savingKey: MutationKey;
  isSaving: () => boolean;
  /** Người dùng muốn đóng form: hỏi về nội dung chưa lưu trước. */
  onLeave: () => void;
  /** Đóng form mà không hỏi; `id` là mục vừa lưu, để focus về đó. */
  onDone: (id: string | null) => void;
  /** Mở lại form với bản mới của mục đang sửa. */
  onReplace: (item: T) => void;
}

interface Options<T> extends EditorProps<T> {
  /** Cách gọi loại mục này giữa câu, như "món". */
  noun: string;
  /** Tên hiện tại trong form. */
  name: string;
  /** Nội dung đang nhập, đã chuẩn hóa, để biết có gì chưa lưu. */
  content: unknown;
  /** Kiểm tra mọi ô, theo thứ tự mắt nhìn. */
  checks: () => Check[];
  send: (item: T | null) => Promise<T>;
  /** Phần gửi riêng sau khi mục đã nằm trên server, như ảnh. Không nêu khi không có gì để gửi. */
  rest?: { noun: string; send: (saved: T) => Promise<T> };
  put: (menu: Menu, saved: T) => Menu;
  find: (menu: Menu) => T[];
  /** Phần nói thêm của lời báo đã lưu. */
  note?: (saved: T) => string;
  onSaved?: (saved: T) => void;
  /** Đổi tên trường của hợp đồng, như `variants[0].price`, thành tên ô trong form. */
  fieldOf?: (path: string) => string;
  /** Câu thay cho lỗi trùng tên của server ở một ô, khi form biết rõ hơn. */
  duplicate?: (field: string) => string;
}

const capitalize = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

/** Phần chung của form món, nhóm và danh mục: kiểm tra, lưu, xung đột, và việc không rõ đã lưu chưa. */
export function useEditor<T extends { id: string; name: string }>(options: Options<T>) {
  const { data, noun, name, content, checks, send, rest, put, find, note, onSaved } = options;
  const { fieldOf = (path) => path, duplicate, savingKey, isSaving, onDone, onReplace } = options;
  /** Mục như server đang có theo lần lưu gần nhất của form này, và nội dung ứng với nó. */
  const [item, setItem] = useState(options.item);
  const now = JSON.stringify(content);
  const [stored, setStored] = useState(now);
  const dirty = now !== stored || rest !== undefined;

  /** Gửi mục nếu nội dung đã đổi, rồi gửi phần riêng. Phần riêng lỗi thì lần sau chỉ gửi những gì chưa lưu. */
  const store = async (): Promise<T> => {
    const saved = item && now === stored ? item : await send(item);
    if (!rest) return saved;
    try {
      return await rest.send(saved);
    } catch (err) {
      if (saved !== item) {
        setItem(saved);
        setStored(now);
        data.saved((menu) => put(menu, saved));
        toast(`Đã lưu ${name.trim()}, chưa lưu ${rest.noun}`);
      }
      throw err;
    }
  };

  const subject = `${capitalize(noun)} này`;
  const saving = useMutation({ mutationKey: savingKey, mutationFn: store });
  const replacing = useMutation({ mutationKey: savingKey, mutationFn: data.fetchLatest });
  const busy = saving.isPending || replacing.isPending;
  const form = useForm(busy);
  const [failure, setFailure] = useState("");
  const [conflict, setConflict] = useState("");
  /** Lần lưu trước không có câu trả lời, nên có thể server đã ghi. */
  const uncertain = useRef(false);

  useUnsaved(
    saving.isPending ? leavingWhileSaving : dirty && (item ? `Bỏ thay đổi của ${item.name}?` : `Bỏ ${noun} đang nhập?`),
  );

  /** Lỗi `err` thuộc về ô nào và nói gì, hoặc null khi là lỗi chung của form. */
  const explain = (err: ApiError): Check | null => {
    if (!err.field) return null;
    const field = fieldOf(err.field);
    if (!checks().some(([known]) => known === field)) return null;
    if (err.code !== "duplicate_name") return [field, err.message];
    if (uncertain.current && !item && field === "name") {
      data.reload();
      return [field, "Tên này đã có, có thể lần lưu trước đã xong. Hãy xem lại danh sách."];
    }
    return [field, duplicate?.(field) || err.message];
  };

  const failed = (err: Error) => {
    const code = err instanceof ApiError ? err.code : "";
    // Form giữ nội dung và version của nó; danh sách cần bản mới để đóng form rồi mở lại là sửa được.
    if (code === "version_conflict" || code === "not_found") data.reload();
    form.focus("save");
    if (isUnclear(err)) {
      uncertain.current = true;
      data.recover(err);
      setFailure("Máy chủ chưa xác nhận nên chưa chắc đã lưu. Hãy kiểm tra mạng rồi bấm Lưu lại.");
      return;
    }
    if (code === "version_conflict") {
      const reason = uncertain.current ? "đã thay đổi, có thể do lần lưu trước của bạn." : "vừa được người khác sửa.";
      setConflict(`${subject} ${reason} Tải bản mới sẽ bỏ nội dung đang nhập.`);
      return;
    }
    const wrong = err instanceof ApiError ? explain(err) : null;
    if (wrong) {
      form.setError(...wrong);
      form.focus(wrong[0]);
    } else {
      setFailure(err.message);
    }
  };

  const submit = () => {
    if (isSaving()) return;
    // Không sửa gì thì không gửi, để version không tăng và người khác không gặp xung đột vô cớ.
    if (item && !dirty) {
      onDone(item.id);
      return;
    }
    setFailure("");
    if (!form.check(checks())) return;
    saving.mutate(undefined, {
      onSuccess: (saved) => {
        toast(`Đã lưu ${name.trim()}`, { description: note?.(saved) });
        data.saved((menu) => put(menu, saved));
        onSaved?.(saved);
        onDone(saved.id);
      },
      onError: failed,
    });
  };

  /** Tải bản mới của mục đang sửa và bỏ nội dung đang nhập. Tải lỗi thì nội dung còn nguyên. */
  const replace = () => {
    setFailure("");
    replacing.mutate(undefined, {
      onSuccess: (menu) => {
        const latest = find(menu).find(({ id }) => id === item?.id);
        if (latest) onReplace(latest);
        else setFailure(`${subject} không còn trên máy chủ.`);
      },
      onError: (err) => setFailure(err.message),
    });
  };

  return {
    item,
    title: item ? `Sửa ${noun}` : `${capitalize(noun)} mới`,
    busy,
    saving: saving.isPending,
    form,
    failure,
    conflict,
    submit,
    replace,
  };
}

export type Editor = ReturnType<typeof useEditor>;
