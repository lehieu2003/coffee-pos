import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { expect, test } from "vitest";
import { TabPanel } from "./TabPanel";
import { Tabs } from "./Tabs";

const tabs = [
  { id: "a", label: "Món" },
  { id: "b", label: "Nhóm tùy chọn" },
];

test("mũi tên đi giữa các tab, Enter mới mở, và chỉ tab đang mở nằm trong thứ tự Tab", async () => {
  const user = userEvent.setup();
  function Page() {
    const [value, setValue] = useState("a");
    return (
      <>
        <Tabs label="Menu" tabs={tabs} value={value} onChange={setValue} />
        <TabPanel tab={value}>Nội dung {value}</TabPanel>
      </>
    );
  }
  render(<Page />);
  const [first, second] = [
    screen.getByRole("tab", { name: "Món" }),
    screen.getByRole("tab", { name: "Nhóm tùy chọn" }),
  ];
  expect(first).toHaveAttribute("aria-selected", "true");
  expect(screen.getByRole("tabpanel", { name: "Món" })).toHaveTextContent("Nội dung a");
  await user.tab();
  expect(first).toHaveFocus();
  await user.keyboard("{ArrowRight}");
  expect(second).toHaveFocus();
  // Có thể còn phải hỏi về nội dung chưa lưu, nên đi ngang qua thì chưa mở.
  expect(first).toHaveAttribute("aria-selected", "true");
  await user.keyboard("{Enter}");
  expect(second).toHaveAttribute("aria-selected", "true");
  expect(screen.getByRole("tabpanel", { name: "Nhóm tùy chọn" })).toHaveTextContent("Nội dung b");
  await user.keyboard("{ArrowRight}");
  expect(first).toHaveFocus();
});
