import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, test } from "vitest";
import { calls, missing } from "@/test/list";
import { failure, offline } from "@/test/server";
import { field, open, sample } from "./testing";

const photo = (name = "ly.jpg", type = "image/jpeg", size = 9) =>
  new File([new Uint8Array(size).fill(200)], name, { type });
const area = () => screen.getByRole("group", { name: "Ảnh" });
const picture = () => area().querySelector("img");
const button = (name: string) => within(area()).getByRole("button", { name });

/** Mở form của Bạc xỉu; `image` là mã ảnh đang có. */
async function start(image?: string) {
  const shop = sample();
  Object.assign(shop.menu.products[0] ?? {}, { image_id: image });
  const view = await open(["manager"], shop);
  await view.edit("Bạc xỉu");
  const pick = async (file: File) => {
    const input = area().querySelector<HTMLInputElement>("input[type=file]");
    if (!input) throw new Error("không có chỗ chọn file");
    await view.user.upload(input, file);
  };
  return { ...view, pick };
}

test("thêm ảnh: xem trước, và chỉ gửi ảnh khi bấm Lưu", async () => {
  const { shop, pick, save } = await start();
  expect(area()).toHaveAccessibleDescription(/JPEG, PNG hoặc WebP, tối đa 10 MB/);
  expect(picture()).toBeNull();
  await pick(photo());
  await waitFor(() => expect(picture()).not.toBeNull());
  expect(shop.of("setProductImage")).toHaveLength(0);
  await save();
  await screen.findByText("Đã lưu Bạc xỉu");
  const [sent] = await calls(shop, "setProductImage", 1);
  expect(sent).toMatchObject({ id: "Bạc xỉu", body: { version: 4, type: "image/jpeg", size: 9, first: 200 } });
  // Không sửa gì khác thì không ghi lại món.
  expect(shop.of("updateProduct")).toHaveLength(0);
});

test("món mới có ảnh: tạo món rồi gửi ảnh với version vừa nhận", async () => {
  const { shop, click, fill, choose, pick, save } = await start();
  await click("Thêm món");
  await fill("Tên món", "Cà phê muối");
  await choose("Danh mục", "Cà phê");
  await fill("Tên size 1", "M");
  await fill("Giá size 1", "39.000");
  await pick(photo());
  await save();
  await screen.findByText("Đã lưu Cà phê muối");
  await calls(shop, "createProduct", 1);
  expect((await calls(shop, "setProductImage", 1))[0]).toMatchObject({ id: "moi-1", body: { version: 1 } });
});

test("đổi ảnh rồi đổi ý thì dùng lại ảnh cũ, không gửi gì", async () => {
  const { shop, click, pick, save } = await start("anh-1");
  await waitFor(() => expect(picture()).not.toBeNull());
  await pick(photo());
  await click("Dùng lại ảnh cũ");
  expect(button("Đổi ảnh")).toHaveFocus();
  await save();
  await waitFor(() => missing("Sửa món"));
  expect(shop.of("setProductImage")).toHaveLength(0);
  expect(shop.of("updateProduct")).toHaveLength(0);
});

test("bỏ ảnh: hỏi lại, đổi ý được, và Lưu mới bỏ", async () => {
  const { shop, click, save } = await start("anh-1");
  await click("Bỏ ảnh");
  const dialog = await screen.findByRole("alertdialog", { name: "Bỏ ảnh của Bạc xỉu?" });
  await click("Hủy");
  await waitFor(() => expect(dialog).not.toBeInTheDocument());
  expect(button("Bỏ ảnh")).toBeInTheDocument();

  await click("Bỏ ảnh");
  await click("Bỏ ảnh");
  await waitFor(() => expect(picture()).toBeNull());
  await click("Dùng lại ảnh cũ");
  await waitFor(() => expect(picture()).not.toBeNull());

  await click("Bỏ ảnh");
  await click("Bỏ ảnh");
  await waitFor(() => expect(button("Dùng lại ảnh cũ")).toBeInTheDocument());
  await save();
  await screen.findByText("Đã lưu Bạc xỉu");
  expect((await calls(shop, "removeProductImage", 1))[0]).toMatchObject({ body: { version: 4 } });
  expect(shop.menu.products[0]?.image_id).toBeUndefined();
});

test("ảnh chưa lưu thì hỏi trước khi rời form", async () => {
  const { click, pick } = await start();
  await pick(photo());
  await click("Đóng");
  expect(await screen.findByRole("alertdialog", { name: "Bỏ thay đổi của Bạc xỉu?" })).toBeInTheDocument();
  await click("Hủy");
});

test.each([
  ["HEIC", photo("IMG_1.HEIC", ""), /HEIC của iPhone.*Tương thích nhất/],
  ["PDF", photo("menu.pdf", "application/pdf"), /không phải ảnh JPEG, PNG hoặc WebP/],
  ["quá 10 MB", photo("lon.jpg", "image/jpeg", 10 * 1024 * 1024 + 1), /lớn hơn 10 MB/],
  ["rỗng", photo("rong.jpg", "image/jpeg", 0), /Không mở được ảnh này/],
])("%s: nói rõ ngay, giữ ảnh cũ", async (_, file, text) => {
  const { pick } = await start("anh-1");
  await pick(file);
  expect(await within(area()).findByRole("alert")).toHaveTextContent(text);
  expect(area()).toHaveAccessibleDescription(text);
  expect(button("Bỏ ảnh")).toBeInTheDocument();
  await pick(photo());
  await waitFor(() => expect(within(area()).queryByRole("alert")).toBeNull());
});

test("trình duyệt không mở được ảnh đã chọn thì báo và bỏ ảnh đó", async () => {
  const { pick } = await start();
  await pick(photo());
  await waitFor(() => expect(picture()).not.toBeNull());
  picture()?.dispatchEvent(new Event("error"));
  expect(await within(area()).findByRole("alert")).toHaveTextContent(/Không mở được ảnh này/);
  expect(picture()).toBeNull();
});

describe("lưu ảnh lỗi", () => {
  test("món đã lưu mà ảnh bị từ chối: nói cả hai, lần sau chỉ gửi ảnh", async () => {
    const { shop, fill, pick, save } = await start();
    await fill("Tên món", "Bạc xỉu đá");
    await pick(photo());
    shop.fail("setProductImage", () => failure(400, "invalid_request", "Không mở được ảnh này.", "image"));
    await save();
    await screen.findByText("Đã lưu Bạc xỉu đá, chưa lưu ảnh");
    expect(within(area()).getByRole("alert")).toHaveTextContent("Không mở được ảnh này.");
    await waitFor(() => expect(button("Đổi ảnh")).toHaveFocus());
    await screen.findByRole("row", { name: "Bạc xỉu đá" });

    shop.fail("setProductImage", null);
    await pick(photo());
    await save();
    await waitFor(() => missing("Sửa món"));
    expect(shop.of("updateProduct")).toHaveLength(1);
    expect((await calls(shop, "setProductImage", 2))[1]).toMatchObject({ body: { version: 5 } });
  });

  test("món mới đã tạo mà ảnh lỗi: lưu lại không tạo món thứ hai", async () => {
    const { shop, click, fill, choose, pick, save } = await start();
    await click("Thêm món");
    await fill("Tên món", "Cà phê muối");
    await choose("Danh mục", "Cà phê");
    await fill("Tên size 1", "M");
    await fill("Giá size 1", "39.000");
    await pick(photo());
    shop.fail("setProductImage", offline);
    await save();
    await screen.findByText(/chưa chắc đã lưu/);
    await screen.findByRole("heading", { name: "Sửa món" });
    shop.fail("setProductImage", null);
    await fill("Mô tả", "Mặn");
    await save();
    await waitFor(() => missing("Sửa món"));
    expect(shop.of("createProduct")).toHaveLength(1);
    expect((await calls(shop, "updateProduct", 1))[0]).toMatchObject({ id: "moi-1", body: { version: 1 } });
    expect((await calls(shop, "setProductImage", 2))[1]).toMatchObject({ body: { version: 2 } });
  });

  test("món đã lưu, ảnh lỗi, rồi bỏ ảnh và sửa tên về như cũ: tên cũ vẫn được gửi", async () => {
    const { shop, click, fill, pick, save } = await start();
    await fill("Tên món", "Bạc xỉu đá");
    await pick(photo());
    shop.fail("setProductImage", () => failure(400, "invalid_request", "Ảnh hỏng.", "image"));
    await save();
    await screen.findByText("Đã lưu Bạc xỉu đá, chưa lưu ảnh");
    await click("Bỏ ảnh");
    await fill("Tên món", "Bạc xỉu");
    await save();
    expect((await calls(shop, "updateProduct", 2))[1]).toMatchObject({ body: { version: 5, name: "Bạc xỉu" } });
  });

  test("người khác vừa sửa món: ảnh không ghi đè, tải bản mới được", async () => {
    const { shop, click, pick, save } = await start();
    await pick(photo());
    Object.assign(shop.menu.products[0] ?? {}, { version: 5, name: "Bạc xỉu nóng" });
    await save();
    await screen.findByText(/^Món này vừa được người khác sửa/);
    await click("Tải bản mới");
    await waitFor(() => expect(field("Tên món")).toHaveValue("Bạc xỉu nóng"));
    expect(picture()).toBeNull();
  });
});
