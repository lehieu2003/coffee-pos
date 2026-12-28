import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { calls, missing, fakeClock } from "@/test/list";
import { field, open, soldOut } from "./testing";

fakeClock();

describe("nhóm tùy chọn", () => {
  test("sửa nhóm gửi lại ID của từng tùy chọn; tùy chọn cũ thêm lại còn hết hàng thì báo", async () => {
    const { shop, click, editGroup, fill, save } = await open();
    await editGroup("Topping");
    expect(field("Tên nhóm")).toHaveFocus();
    await fill("Tên tùy chọn 1", "Trân châu đen");
    await click("Thêm tùy chọn");
    expect(field("Giá thêm tùy chọn 3")).toHaveValue("0");
    await fill("Tên tùy chọn 3", "Kem cheese");
    await fill("Giá thêm tùy chọn 3", "10.000");
    await fill("Chọn ít nhất", "1");
    await fill("Chọn nhiều nhất", "2");
    await click("Đang dùng", "checkbox");
    await save();
    expect(await calls(shop, "updateModifierGroup", 1)).toEqual([
      {
        name: "Topping",
        min_select: 1,
        max_select: 2,
        active: false,
        version: 2,
        modifiers: [
          { id: "Topping Trân châu", name: "Trân châu đen", price: 5000, position: 0, active: true },
          { id: "Topping Thạch", name: "Thạch", price: 7000, position: 1, active: true },
          { name: "Kem cheese", price: 10000, position: 2, active: true },
        ],
      },
    ]);
    await screen.findByText("Đang hết hàng: Kem cheese");
    expect(soldOut("Kem cheese")).toBeChecked();
    await waitFor(() => expect(screen.getByRole("button", { name: "Sửa nhóm Topping" })).toHaveFocus());
  });

  test("thêm nhóm gửi đủ quy tắc chọn; quy tắc sai thì không gửi", async () => {
    const { shop, click, fill, save } = await open();
    await click("Nhóm tùy chọn", "tab");
    await click("Thêm nhóm");
    await fill("Tên nhóm", "Sữa");
    await fill("Tên tùy chọn 1", "Sữa tươi");
    await fill("Chọn ít nhất", "2");
    expect(field("Chọn nhiều nhất")).toHaveValue("1");
    await save();
    expect(field("Chọn ít nhất")).toHaveAccessibleDescription("Không được lớn hơn số nhiều nhất");
    for (const bad of ["x", "51", "1.5", ""]) {
      await fill("Chọn ít nhất", bad);
      await save();
      expect(field("Chọn ít nhất")).toHaveAccessibleDescription("Nhập số từ 0 đến 50");
    }
    expect(shop.of("createModifierGroup")).toHaveLength(0);
    await fill("Chọn ít nhất", "1");
    await fill("Chọn nhiều nhất", "2");
    await click("Đang dùng", "checkbox");
    await save();
    expect(await calls(shop, "createModifierGroup", 1)).toEqual([
      {
        name: "Sữa",
        min_select: 1,
        max_select: 2,
        active: false,
        modifiers: [{ name: "Sữa tươi", price: 0, position: 0, active: true }],
      },
    ]);
    await screen.findByText("Đã lưu Sữa");
    await waitFor(() => expect(screen.getByRole("button", { name: "Sửa nhóm Sữa" })).toHaveFocus());
  });

  test("danh sách nhóm nói quy tắc chọn, giá thêm và trạng thái", async () => {
    const { click } = await open();
    await click("Nhóm tùy chọn", "tab");
    const list = screen.getByRole("list", { name: "Danh sách nhóm tùy chọn" });
    for (const text of ["Chọn tối đa 3", "Trân châu", "5.000đ", "Ngừng dùng"]) {
      expect(within(list).getAllByText(text)[0]).toBeInTheDocument();
    }
    missing("Kem cheese");
  });
});

test("danh mục: thêm xếp cuối; ngừng bán thì nói bao nhiêu món bị ẩn", async () => {
  const { shop, click, editCategory, fill, save } = await open();
  await click("Thêm danh mục");
  await fill("Tên danh mục", "Bánh");
  await fill("Thứ tự", "10001");
  await save();
  expect(field("Thứ tự")).toHaveAccessibleDescription("Nhập số từ 0 đến 10000");
  await fill("Thứ tự", "3");
  await save();
  expect(await calls(shop, "createCategory", 1)).toEqual([{ name: "Bánh", position: 3, active: true }]);
  await screen.findByText("Đã lưu Bánh");
  await editCategory("Cà phê");
  expect(field("Tên danh mục")).toHaveFocus();
  await click("Đang bán", "checkbox");
  expect(screen.getByText("2 món đang bán sẽ bị ẩn")).toBeInTheDocument();
  await save();
  expect(await calls(shop, "updateCategory", 1)).toEqual([{ name: "Cà phê", position: 0, active: false, version: 3 }]);
  expect((await screen.findAllByText("Đang ẩn: danh mục ngừng bán"))[0]).toBeInTheDocument();
});
