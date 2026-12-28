import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import type { Schemas } from "@/platform/api";
import { calls, missing, settle, fakeClock } from "@/test/list";
import { field, open } from "./testing";

fakeClock();

describe("món", () => {
  test("thêm món: focus sẵn ở tên, gửi đủ size, giá và nhóm", async () => {
    const { shop, click, fill, choose, save } = await open();
    await click("Thêm món");
    expect(field("Tên món")).toHaveFocus();
    await fill("Tên món", "Bạc xỉu");
    await choose("Danh mục", "Trà");
    await fill("Tên size 1", "M");
    await fill("Giá size 1", "35.000");
    await click("Thêm size");
    await fill("Tên size 2", "L");
    await fill("Giá size 2", "45000");
    await choose("Thêm nhóm tùy chọn", "Đường");
    await save();
    expect(await calls(shop, "createProduct", 1)).toEqual([
      {
        name: "Bạc xỉu",
        category_id: "Trà",
        description: "",
        position: 5,
        active: true,
        variants: [
          { name: "M", price: 35000, position: 0, active: true },
          { name: "L", price: 45000, position: 1, active: true },
        ],
        modifier_group_ids: ["Đường"],
      },
    ]);
    await screen.findByText("Đã lưu Bạc xỉu");
    missing("Món mới");
  });

  test("sửa món gửi lại ID, version, vị trí và nhóm đã ngừng dùng", async () => {
    const { shop, saveOther } = await open();
    await saveOther();
    expect(await calls(shop, "updateProduct", 1)).toEqual([
      {
        name: "Bạc xỉu đá",
        category_id: "Cà phê",
        description: "Nhiều sữa",
        position: 3,
        active: true,
        version: 4,
        variants: [
          { id: "Bạc xỉu M", name: "M", price: 35000, position: 0, active: true },
          { id: "Bạc xỉu L", name: "L", price: 45000, position: 1, active: true },
        ],
        modifier_group_ids: ["Đá", "Đường"],
      },
    ]);
  });

  test("giá sai thì không gửi, chữ còn nguyên và focus ở ô sai", async () => {
    const { shop, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    for (const bad of ["35.5", "-1", "abc", "", "100.000.001"]) {
      await fill("Giá size 2", bad);
      await save();
      expect(field("Giá size 2")).toBeInvalid();
      expect(field("Giá size 2")).toHaveFocus();
      expect(field("Giá size 2")).toHaveValue(bad);
    }
    expect(field("Giá size 2")).toHaveAccessibleDescription("Giá phải từ 0 đến 100.000.000đ");
    expect(shop.of("updateProduct")).toHaveLength(0);
  });

  test("rời ô thì giá đúng được viết lại, giá sai được báo", async () => {
    const { click, edit, fill } = await open();
    await edit("Bạc xỉu");
    await fill("Giá size 1", "39000");
    await fill("Giá size 2", "4x");
    expect(field("Giá size 2")).toBeValid();
    expect(field("Giá size 1")).toHaveValue("39.000");
    await click("Tên món", "textbox");
    expect(field("Giá size 2")).toHaveAccessibleDescription("Nhập số tiền, như 35.000");
  });

  test("mọi cách viết giá đều thành 35.000 khi rời ô", async () => {
    const { click, edit, fill } = await open();
    await edit("Đen đá");
    for (const typed of ["35k", "35 000", "35\u00a0000", "35.000 VND", "35.000Đ"]) {
      await fill("Giá size 1", typed);
      await click("Tên món", "textbox");
      expect(field("Giá size 1")).toHaveValue("35.000");
    }
  });

  test("giá từ 1đ đến 999đ bị chặn vì gần như luôn thiếu ba số 0; 0đ thì được", async () => {
    const { shop, click, edit, editGroup, fill, save } = await open();
    await edit("Đen đá");
    for (const [typed, message] of [
      ["35", "Giá này là 35đ. Nếu là 35 nghìn, hãy nhập 35.000"],
      ["035", "Giá này là 35đ. Nếu là 35 nghìn, hãy nhập 35.000"],
      ["1", "Giá này là 1đ. Nếu là 1 nghìn, hãy nhập 1.000"],
      ["999", "Giá này là 999đ. Nếu là 999 nghìn, hãy nhập 999.000"],
    ] as const) {
      await fill("Giá size 1", typed);
      await click("Tên món", "textbox");
      expect(field("Giá size 1")).toHaveAccessibleDescription(message);
      await save();
      expect(field("Giá size 1")).toHaveFocus();
    }
    expect(shop.of("updateProduct")).toHaveLength(0);
    await fill("Giá size 1", "0");
    await save();
    const [body] = await calls<Schemas["ProductUpdate"]>(shop, "updateProduct", 1);
    expect(body?.variants[0]?.price).toBe(0);
    await screen.findByText("Đã lưu Đen đá");

    await editGroup("Topping");
    await fill("Giá thêm tùy chọn 1", "5");
    await save();
    expect(field("Giá thêm tùy chọn 1")).toHaveAccessibleDescription("Giá này là 5đ. Nếu là 5 nghìn, hãy nhập 5.000");
    expect(shop.of("updateModifierGroup")).toHaveLength(0);
  });

  test("nhiều ô sai: ô nào cũng báo, focus ở ô đầu tiên theo mắt nhìn", async () => {
    const { click, fill, save } = await open();
    await click("Thêm món");
    await fill("Giá size 1", "abc");
    await save();
    for (const text of ["Nhập tên món", "Chọn một danh mục", "Nhập tên size", "Nhập số tiền, như 35.000"]) {
      expect(screen.getByText(text)).toBeInTheDocument();
    }
    expect(field("Tên món")).toHaveFocus();
  });

  test("thêm, chuyển và bỏ size; focus không bao giờ mất", async () => {
    const { shop, user, click, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    await click("Thêm size");
    expect(field("Tên size 3")).toHaveFocus();
    await user.keyboard("S");
    await fill("Giá size 3", "30.000");
    await click("Chuyển size 3 lên");
    expect(screen.getByRole("button", { name: "Chuyển size 2 lên" })).toHaveFocus();
    await click("Chuyển size 2 lên");
    expect(screen.getByRole("button", { name: "Chuyển size 1 xuống" })).toHaveFocus();
    expect(screen.getByRole("button", { name: "Chuyển size 1 lên" })).toBeDisabled();
    await click("Bỏ size 3");
    expect(screen.getByRole("button", { name: "Thêm size" })).toHaveFocus();
    await click("Chuyển nhóm Đá xuống");
    expect(screen.getByRole("button", { name: "Chuyển nhóm Đá lên" })).toHaveFocus();
    await save();
    const [body] = await calls<Schemas["ProductUpdate"]>(shop, "updateProduct", 1);
    expect(body?.variants).toEqual([
      { name: "S", price: 30000, position: 0, active: true },
      { id: "Bạc xỉu M", name: "M", price: 35000, position: 1, active: true },
    ]);
    expect(body?.modifier_group_ids).toEqual(["Đường", "Đá"]);
  });

  test("bỏ nhóm khỏi món", async () => {
    const { shop, click, edit, save } = await open();
    await edit("Bạc xỉu");
    await click("Bỏ nhóm Đường");
    expect(screen.getByRole("combobox", { name: "Thêm nhóm tùy chọn" })).toHaveFocus();
    await save();
    const [body] = await calls<Schemas["ProductUpdate"]>(shop, "updateProduct", 1);
    expect(body?.modifier_group_ids).toEqual(["Đá"]);
  });

  test("món cần ít nhất một size", async () => {
    const { shop, click, edit, save } = await open();
    await edit("Đen đá");
    await click("Bỏ size 1");
    await save();
    expect(screen.getByText("Món cần ít nhất một size")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Thêm size" })).toHaveFocus();
    expect(shop.of("updateProduct")).toHaveLength(0);
    await click("Thêm size");
    missing("Món cần ít nhất một size");
  });

  test("ngừng bán món; món mới xếp cùng lượt với món cuối", async () => {
    const { shop, click, edit, fill, choose, save } = await open();
    await edit("Đen đá");
    await click("Đang bán", "checkbox");
    await save();
    expect((await calls<Schemas["ProductUpdate"]>(shop, "updateProduct", 1))[0]?.active).toBe(false);
    await screen.findByText("Đã lưu Đen đá");
    await click("Thêm món");
    await fill("Tên món", "Món thử");
    await choose("Danh mục", "Cà phê");
    await fill("Tên size 1", "M");
    await fill("Giá size 1", "20.000");
    await click("Đang bán", "checkbox");
    await save();
    expect((await calls(shop, "createProduct", 1))[0]).toMatchObject({ active: false, position: 5 });
  });

  test("lưu xong thì thấy món vừa lưu và focus ở đó, dù bộ lọc đang che", async () => {
    const { click, fill, choose, save } = await open();
    await click("Theo mùa Ngừng bán");
    await fill("Tìm món", "dao");
    await click("Thêm món");
    expect(screen.getByRole("combobox", { name: "Danh mục" })).toHaveTextContent("Theo mùa (ngừng bán)");
    await fill("Tên món", "Cà phê muối");
    await choose("Danh mục", "Cà phê");
    await fill("Tên size 1", "M");
    await fill("Giá size 1", "39.000");
    await save();
    await waitFor(() => expect(screen.getByRole("row", { name: "Cà phê muối" })).toHaveFocus());
    expect(screen.getByRole("row", { name: "Bạc xỉu" })).toBeInTheDocument();
    expect(field("Tìm món")).toHaveValue("");
  });

  test("35.000 và 35000 là một giá; không đổi gì thì Enter và Lưu chỉ đóng form", async () => {
    const { shop, user, click, edit, fill, save } = await open();
    await edit("Bạc xỉu");
    await fill("Giá size 1", "35000");
    await user.keyboard("{Enter}");
    missing("Sửa món");
    await edit("Bạc xỉu");
    await save();
    missing("Sửa món");
    await settle();
    expect(shop.of("updateProduct")).toHaveLength(0);
    // Form thêm mới còn trống thì vẫn phải báo thiếu gì.
    await click("Thêm món");
    await save();
    expect(screen.getByText("Nhập tên món")).toBeInTheDocument();
  });

  test("Enter lưu, Enter đang giữ thì không", async () => {
    const { shop, user, edit, editCategory, fill } = await open();
    await edit("Bạc xỉu");
    await fill("Giá size 2", "49k");
    expect(fireEvent.keyDown(field("Giá size 2"), { key: "Enter", repeat: true })).toBe(false);
    await user.keyboard("{Enter}");
    const [body] = await calls<Schemas["ProductUpdate"]>(shop, "updateProduct", 1);
    expect(body?.variants[1]?.price).toBe(49000);
    await screen.findByText("Đã lưu Bạc xỉu");
    await editCategory("Cà phê");
    await fill("Tên danh mục", "Cà phê máy");
    await user.keyboard("{Enter}");
    await calls(shop, "updateCategory", 1);
  });

  test("Enter trong ô mô tả là xuống dòng", async () => {
    const { shop, user, edit } = await open();
    await edit("Đen đá");
    await user.type(field("Mô tả"), "Đậm{Enter}ít đường");
    expect(field("Mô tả")).toHaveValue("Đậm\nít đường");
    expect(shop.of("updateProduct")).toHaveLength(0);
  });

  test("tên dài hơn 100 ký tự và mô tả dài hơn 500 ký tự bị chặn", async () => {
    const { user, click, edit } = await open();
    await edit("Đen đá");
    await user.clear(field("Tên món"));
    await user.click(field("Tên món"));
    await user.paste("ề".normalize("NFD").repeat(100));
    await user.click(field("Mô tả"));
    expect(field("Tên món")).toBeValid();
    await user.paste("a".repeat(501));
    await user.type(field("Tên món"), "a");
    await click("Đang bán", "checkbox");
    expect(field("Tên món")).toHaveAccessibleDescription("Tên dài tối đa 100 ký tự");
    expect(field("Mô tả")).toHaveAccessibleDescription("Mô tả dài tối đa 500 ký tự");
  });
});
