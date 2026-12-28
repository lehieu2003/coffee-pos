import { act, screen } from "@testing-library/react";
import { expect, test } from "vitest";
import { field, open, soldOut } from "./testing";

test("máy khác đổi menu thì danh sách mới ngay, và form đang sửa giữ nguyên", async () => {
  const { host, shop, edit, fill } = await open();
  await edit("Bạc xỉu");
  await fill("Tên món", "Bạc xỉu đá");
  Object.assign(shop.menu.product("Cà phê muối", "Cà phê", { M: 39000 }), { sold_out: true });
  act(() => host.change(["menu"]));
  expect(await screen.findByRole("row", { name: "Cà phê muối" })).toBeVisible();
  expect(soldOut("Cà phê muối")).toBeChecked();
  expect(field("Tên món")).toHaveValue("Bạc xỉu đá");
  expect(field("Tên món")).toHaveFocus();
});
