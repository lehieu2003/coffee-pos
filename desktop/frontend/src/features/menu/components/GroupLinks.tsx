import { Status } from "@/shared/ui/Status";
import { Select } from "@/shared/ui/Select";
import type { Form } from "@/shared/hooks/useForm";
import { type Group, marked } from "../model/menu";
import { Mover } from "./Mover";
import { moved } from "../model/moved";

const maxGroups = 20;

interface GroupLinksProps {
  groups: Group[];
  /** ID của các nhóm món này dùng, theo thứ tự khách chọn. */
  chosen: string[];
  onChange: (chosen: string[]) => void;
  form: Form;
  busy: boolean;
}

/** Các nhóm tùy chọn của món. */
export function GroupLinks({ groups, chosen, onChange, form, busy }: GroupLinksProps) {
  const rest = groups.filter((group) => !chosen.includes(group.id));
  return (
    <>
      {chosen.map((id, index) => {
        const group = groups.find((g) => g.id === id);
        return (
          <div key={id} className="flex w-full items-center gap-8">
            <div className="flex min-w-0 grow flex-col items-start gap-4">
              <span className="max-w-full wrap-break-word">{group?.name}</span>
              {group && !group.active && <Status tone="neutral">Ngừng dùng</Status>}
            </div>
            <Mover
              form={form}
              field={`group-${id}`}
              name={`nhóm ${group?.name}`}
              index={index}
              count={chosen.length}
              busy={busy}
              onMove={(to) => onChange(moved(chosen, index, to))}
              onRemove={() => {
                onChange(chosen.filter((other) => other !== id));
                form.focus("groups");
              }}
            />
          </div>
        );
      })}
      {rest.length > 0 && chosen.length < maxGroups && (
        <Select
          label="Thêm nhóm tùy chọn"
          placeholder="Chọn nhóm"
          value={null}
          onChange={(group: Group) => onChange([...chosen, group.id])}
          options={rest}
          name={(group) => marked(group, "ngừng dùng")}
          disabled={busy}
          ref={form.control("groups")}
        />
      )}
    </>
  );
}
