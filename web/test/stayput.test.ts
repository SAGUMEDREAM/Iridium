import { expect, test } from "vitest";
import { stayShift } from "../src/stayput";

test("the row goes as far as the key pressed must, and no further than it fits", () => {
  // Room enough: all of it.
  expect(stayShift(0, 40, 100, 100)).toBe(40);
  expect(stayShift(10, -30, 100, 100)).toBe(-20);
  // Room for part of it only.
  expect(stayShift(0, 40, 100, 25)).toBe(25);
  expect(stayShift(0, -40, 15, 100)).toBe(-15);
  // Past an edge (its keys grew): back in, nothing pressed.
  expect(stayShift(30, 0, 50, -12)).toBe(18);
});
