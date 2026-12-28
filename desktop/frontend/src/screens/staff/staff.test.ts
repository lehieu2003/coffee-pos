import { expect, test } from "vitest";
import type { Role } from "@/lib/roles";
import { nameProblem, passwordProblem, usernameProblem } from "./checks";
import { applyEdits } from "./staff";

test.each([
  [nameProblem, "ề".repeat(100), true],
  [nameProblem, "ề".normalize("NFD").repeat(100), true],
  [nameProblem, "ề".repeat(101), false],
  [nameProblem, `  ${"a".repeat(100)}  `, true],
  [nameProblem, "   ", false],
  [passwordProblem, "a".repeat(9), false],
  [passwordProblem, "a".repeat(10), true],
  [passwordProblem, "ề".repeat(128), true],
  [passwordProblem, "a".repeat(129), false],
  [usernameProblem, " lan ", true],
  [usernameProblem, "a", false],
  [usernameProblem, "a".repeat(50), true],
  [usernameProblem, "a".repeat(51), false],
])("%o với %o", (problem, text, fine) => {
  expect(problem(text) === "").toBe(fine);
});

test("vai trò mà bản app này chưa biết thì còn nguyên khi sửa vai trò khác", () => {
  const roaster = "roaster" as Role;
  expect(applyEdits({ add: ["barista"], remove: ["cashier"] }, ["cashier", roaster])).toEqual(["barista", roaster]);
});
