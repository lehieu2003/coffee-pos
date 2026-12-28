import type { Schemas } from "@/platform/api";
import { type Answer, key, put, refuse } from "./shop-rules";

type Menu = Schemas["Menu"];

/** Menu của server giả: dữ liệu mẫu, và quy tắc lưu mà màn Menu dựa vào. */
export class MenuStore {
  categories: Schemas["Category"][] = [];
  products: Schemas["Product"][] = [];
  modifier_groups: Schemas["ModifierGroup"][] = [];
  private last = 0;

  private id(): string {
    return `moi-${++this.last}`;
  }

  category(name: string, patch: Partial<Schemas["Category"]> = {}): Schemas["Category"] {
    const added = { id: name, name, position: this.categories.length, active: true, version: 1, ...patch };
    this.categories.push(added);
    return added;
  }

  /** Thêm sẵn một món; `prices` là giá của từng size, như `{ M: 35000 }`. */
  product(name: string, category_id: string, prices: Record<string, number>, patch: Partial<Schemas["Product"]> = {}) {
    const variants = Object.entries(prices).map(([size, price], position) => ({
      id: `${name} ${size}`,
      name: size,
      price,
      position,
      active: true,
    }));
    const added: Schemas["Product"] = {
      id: name,
      category_id,
      name,
      description: "",
      position: 0,
      active: true,
      sold_out: false,
      version: 1,
      variants,
      modifier_group_ids: [],
      ...patch,
    };
    this.products.push(added);
    return added;
  }

  group(name: string, prices: Record<string, number>, patch: Partial<Schemas["ModifierGroup"]> = {}) {
    const modifiers = Object.entries(prices).map(([option, price], position) => ({
      id: `${name} ${option}`,
      name: option,
      price,
      position,
      active: true,
      sold_out: false,
    }));
    const added = { id: name, name, min_select: 0, max_select: 1, active: true, version: 1, modifiers, ...patch };
    this.modifier_groups.push(added);
    return added;
  }

  /** Menu mà server trả về; `all` là kèm mục ngừng dùng. */
  shown(all: boolean): Menu {
    const { products, modifier_groups } = this;
    if (all) return { categories: this.categories, products, modifier_groups };
    const categories = this.categories.filter((c) => c.active);
    const active = <T extends { active: boolean }>(list: T[]) => list.filter((x) => x.active);
    return {
      categories,
      products: active(this.products)
        .filter((p) => categories.some((c) => c.id === p.category_id))
        .map((p) => ({ ...p, variants: active(p.variants) })),
      modifier_groups: active(this.modifier_groups).map((g) => ({ ...g, modifiers: active(g.modifiers) })),
    };
  }

  /** Lỗi chung của việc lưu một mục, hoặc null khi lưu được. */
  private refuseSave(
    list: { id: string; name: string; active: boolean; version: number }[],
    body: { name: string; version: number },
    id: string,
  ): Answer | null {
    const now = list.find((x) => x.id === id);
    if (id && !now) return refuse(404, "not_found", "Không tìm thấy. Hãy tải lại.");
    if (now && now.version !== body.version)
      return refuse(409, "version_conflict", "Người khác vừa sửa mục này. Hãy tải lại.");
    const same = list.find((x) => x.id !== id && key(x.name) === key(body.name));
    if (same) return refuse(409, "duplicate_name", same.active ? "Tên đã có" : "Tên đã có, đang ngừng dùng", "name");
    return null;
  }

  saveCategory(body: Schemas["CategoryUpdate"], id: string) {
    const refused = this.refuseSave(this.categories, body, id);
    if (refused) return refused;
    return put(this.categories, { ...body, id: id || this.id(), version: (body.version ?? 0) + 1 });
  }

  /** Các dòng sau khi lưu: dòng không được gửi thì ngừng dùng, dòng mới trùng tên dòng ngừng dùng thì dùng lại nó. */
  private rows<T extends { id: string; name: string; active: boolean }>(
    old: T[],
    sent: { id?: string; name: string }[],
    path: string,
    fresh: Partial<T>,
  ): T[] | Answer {
    const kept = new Set(sent.map((row) => row.id));
    const retired = old.filter((row) => !kept.has(row.id));
    const out: T[] = [];
    for (const [i, row] of sent.entries()) {
      if (sent.findIndex((other) => key(other.name) === key(row.name)) < i)
        return refuse(409, "duplicate_name", "Tên bị trùng", `${path}[${i}].name`);
      const again = retired.find((other) => key(other.name) === key(row.name));
      if (row.id && again) return refuse(409, "duplicate_name", "Tên đã có, đang ngừng dùng", `${path}[${i}].name`);
      const before = old.find((other) => other.id === (row.id ?? again?.id));
      if (row.id && !before) return refuse(400, "invalid_request", "Dòng không còn.", `${path}[${i}].id`);
      out.push({ ...fresh, ...before, ...row, id: before?.id ?? this.id() } as unknown as T);
    }
    const names = new Set(out.map((row) => row.id));
    return [...out, ...old.filter((row) => !names.has(row.id)).map((row) => ({ ...row, active: false }))];
  }

  saveProduct(body: Schemas["ProductUpdate"], id: string) {
    const refused = this.refuseSave(
      this.products.filter((p) => p.category_id === body.category_id || p.id === id),
      body,
      id,
    );
    if (refused) return refused;
    const old = this.products.find((p) => p.id === id);
    const variants = this.rows(old?.variants ?? [], body.variants, "variants", {});
    if (variants instanceof Response) return variants;
    const sold_out = old?.sold_out ?? false;
    const version = (body.version ?? 0) + 1;
    return put(this.products, { ...body, id: id || this.id(), sold_out, version, variants, image_id: old?.image_id });
  }

  /** Đổi ảnh của món; `image` là false thì bỏ ảnh. */
  setImage(id: string, version: number, image: boolean) {
    const product = this.products.find((p) => p.id === id);
    if (!product) return refuse(404, "not_found", "Không tìm thấy món");
    if (product.version !== version) return refuse(409, "version_conflict", "Món này vừa được người khác sửa");
    const { image_id: _, ...rest } = product;
    return put(this.products, { ...rest, version: version + 1, ...(image && { image_id: `anh-${this.id()}` }) });
  }

  saveGroup(body: Schemas["ModifierGroupUpdate"], id: string) {
    const refused = this.refuseSave(this.modifier_groups, body, id);
    if (refused) return refused;
    const old = this.modifier_groups.find((g) => g.id === id);
    const modifiers = this.rows(old?.modifiers ?? [], body.modifiers, "modifiers", { sold_out: false });
    if (modifiers instanceof Response) return modifiers;
    return put(this.modifier_groups, {
      ...body,
      id: id || this.id(),
      version: (body.version ?? 0) + 1,
      modifiers,
    });
  }

  setSoldOut<T extends { id: string; sold_out: boolean }>(
    list: T[],
    id: string,
    { sold_out }: Schemas["Availability"],
  ) {
    const item = list.find((x) => x.id === id);
    if (!item) return refuse(404, "not_found", "Không tìm thấy. Hãy tải lại.");
    item.sold_out = sold_out;
    return item;
  }
}
