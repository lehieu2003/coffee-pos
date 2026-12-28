import { LockIcon } from "@phosphor-icons/react/dist/csr/Lock";
import { LockOpenIcon } from "@phosphor-icons/react/dist/csr/LockOpen";
import { useEffect, useEffectEvent, useState } from "react";
import { DangerOutline, Secondary } from "@/shared/ui/Button";
import { Confirm } from "@/shared/ui/Confirm";
import { toast } from "@/shared/ui/toast";
import { isUnclear } from "@/platform/errors";
import { named, type Staff } from "../model/staff";
import { explain, type StaffFormProps, useRequest } from "./useStaffForm";

interface LockProps extends Pick<StaffFormProps, "savingKey" | "isSaving" | "data" | "onSaved"> {
  person: Staff;
  /** Đây là tài khoản đang đăng nhập. */
  self: boolean;
  busy: boolean;
  /** Đã khóa hoặc mở khóa xong: đưa focus về hàng của người đó. */
  onLocked: (person: Staff) => void;
}

const verb = (active: boolean) => (active ? "mở khóa" : "khóa");

/** Lời của hộp hỏi trước khi đưa `person` thành khóa, hoặc hết khóa khi `active`. */
function wording(person: Staff, self: boolean, active: boolean) {
  if (active) {
    return {
      title: `Mở khóa tài khoản ${named(person)}?`,
      message: `${person.display_name} đăng nhập lại được bằng mật khẩu đang có.`,
      action: "Mở khóa tài khoản",
      busyLabel: "Đang mở khóa…",
    };
  }
  const asked = self
    ? {
        title: "Khóa tài khoản của chính bạn?",
        message:
          "Bạn bị đăng xuất ngay trên mọi máy, kể cả máy này, và chỉ đăng nhập lại được sau khi một quản lý khác mở khóa.",
      }
    : {
        title: `Khóa tài khoản ${named(person)}?`,
        message: `${person.display_name} bị đăng xuất ngay trên mọi máy và không đăng nhập được cho đến khi được mở khóa.`,
      };
  return { ...asked, action: "Khóa tài khoản", busyLabel: "Đang khóa…" };
}

/** Nút khóa hoặc mở khóa, và hộp hỏi lại trước khi làm. */
export function Lock({ person, self, busy, onSaved, onLocked, ...rest }: LockProps) {
  const { data } = rest;
  // Chỉ gửi `active`, nên không đụng đến thay đổi của người khác.
  const locking = useRequest(rest, (active: boolean) => data.send.patch(person.id, { active }));
  /** Trạng thái mà hộp đang hỏi, null khi hộp đóng. Hộp giữ câu hỏi của nó dù người này vừa bị người khác đổi. */
  const [asking, setAsking] = useState<boolean | null>(null);
  const [failure, setFailure] = useState("");
  /**
   * Lần gửi không rõ kết quả: đã xong hay chưa thì danh sách được đọc sau lần tải `after` mới cho biết. Server có thể làm
   * xong muộn, nên chưa thấy xong thì lần tải sau vẫn được xét, đến khi hộp đóng hoặc gửi lại.
   */
  const [lost, setLost] = useState<{ active: boolean; after: number } | null>(null);

  const ask = () => {
    setFailure("");
    setLost(null);
    setAsking(!person.active);
  };
  // Focus về hàng, không về nút: nút vừa đổi thành việc ngược lại, và Enter lần nữa sẽ làm luôn việc đó.
  const finish = (saved: Staff) => {
    setLost(null);
    setAsking(null);
    toast(`Đã ${verb(saved.active)} tài khoản ${saved.display_name}`);
    onLocked(saved);
  };
  const send = (active: boolean) => {
    setFailure("");
    setLost(null);
    locking.run(active, {
      onSuccess: (saved) => {
        onSaved(saved);
        finish(saved);
        // Server đã hủy phiên này. Đăng xuất luôn, thay vì để lần gọi sau đòi đăng nhập lại mà không được.
        if (self && !active) void data.logout();
      },
      onError: (err) => {
        if (isUnclear(err)) setLost({ active, after: data.lastStep() });
        setFailure(
          explain(err, `Chưa rõ đã ${verb(active)} hay chưa. Đang đọc lại từ máy chủ; đã xong thì hộp này tự đóng.`),
        );
      },
    });
  };

  const settle = useEffectEvent((active: boolean) => {
    if (person.active === active) {
      finish(person);
      return;
    }
    setLost({ active, after: data.step });
    setFailure(`Máy chủ chưa ${verb(active)} tài khoản này. Hãy bấm lại.`);
  });
  useEffect(() => {
    // oxlint-disable-next-line react/set-state-in-effect -- Báo đã xong và chuyển focus là việc bên ngoài lần dựng.
    if (lost && data.step > lost.after) settle(lost.active);
  }, [lost, data.step]);

  const Button = person.active ? DangerOutline : Secondary;
  return (
    <>
      <Button
        label={person.active ? "Khóa tài khoản" : "Mở khóa tài khoản"}
        icon={person.active ? LockIcon : LockOpenIcon}
        disabled={busy}
        onClick={ask}
      />
      <Confirm
        {...wording(person, self, asking ?? !person.active)}
        open={asking !== null}
        busy={locking.pending}
        dangerous={asking === false}
        failure={failure}
        onConfirm={() => asking !== null && send(asking)}
        onCancel={() => {
          setLost(null);
          setAsking(null);
        }}
      />
    </>
  );
}
