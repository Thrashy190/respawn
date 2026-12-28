import { expect, test } from "vitest";
import { describeState, gigabytes, isBusy, isUp, size } from "./format";

test("sizes", () => {
  expect(size(0)).toBe("0 B");
  expect(size(56_623_034)).toBe("57 MB");
  expect(size(1_300_000_000)).toBe("1.3 GB");
  expect(gigabytes(1536)).toBe("1.5 GB");
});

test("a task under way blocks the buttons, and a crash can still be stopped", () => {
  expect(isBusy("backing up")).toBe(true);
  expect(isBusy("stopped")).toBe(false);
  expect(isUp("crashing")).toBe(true);
  expect(describeState("backing up")).toEqual({ label: "Backing up…", tone: "wait" });
});
