import { expect, test } from "vitest";
import { ago, byGame, describeState, gigabytes, isBusy, isUp, lineTone, size } from "./format";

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

test("how long ago", () => {
  const now = Date.parse("2026-12-28T12:00:00Z");
  expect(ago("2026-12-28T11:59:50Z", now)).toBe("just now");
  expect(ago("2026-12-28T11:15:00Z", now)).toBe("45 min ago");
  expect(ago("2026-12-27T12:00:00Z", now)).toBe("24 h ago");
  expect(ago("2026-12-20T12:00:00Z", now)).toBe("8 days ago");
});

test("warnings and errors stand out in the log", () => {
  expect(lineTone("[05:18:33] [main/WARN]: slow")).toBe("wait");
  expect(lineTone("java.io.IOException: no")).toBe("bad");
  expect(lineTone("> time set day")).toBe("mine");
  expect(lineTone("[05:18:36] [Server thread/INFO]: Done")).toBeUndefined();
});

test("servers are grouped by game, and one without a game is still shown", () => {
  const game = (id: string, software: string) => ({
    id,
    name: id,
    terms: { name: "", url: "" },
    editions: [{ id, name: id, about: "", software: [{ id: software, name: software, about: "", mods: "" }], options: null, account: "", operators: false, byName: false }],
  });
  const groups = byGame([game("chess", "club"), game("go", "board"), game("cards", "deck")], [{ software: "deck" }, { software: "gone" }, { software: "club" }, { software: "deck" }]);
  expect(groups.map((g) => [g.id, g.servers.length])).toEqual([
    ["chess", 1],
    ["cards", 2],
    ["", 1],
  ]);
});
