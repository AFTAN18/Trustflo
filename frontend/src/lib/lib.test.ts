import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AGREE, buildRoom, outline, PEOPLE } from "../room/layout";
import type { Poll, PollPage, Results } from "./api";
import { findInsight } from "./insight";
import { percentages } from "./percent";
import { isSlow, watchSlow } from "./slow";
import { applyResults } from "./useLivePoll";

const poll: Poll = {
  slug: "s",
  question: "Q?",
  options: [
    { id: "o1", text: "Yes" },
    { id: "o2", text: "No" },
  ],
  demo: false,
  closed: false,
  closesAt: null,
  createdAt: "",
};
const results = (version: number, yes: number, no: number, expected: number | null = null): Results => ({
  version,
  total: yes + no,
  options: [
    { id: "o1", votes: yes, guesses: 5, expected },
    { id: "o2", votes: no, guesses: 0, expected: null },
  ],
});

describe("percentages", () => {
  it.each([
    [[1, 1, 1], [34, 33, 33]],
    [[0, 0], [0, 0]],
    [[2, 1], [67, 33]],
    [[1, 1, 1, 1, 1, 1], [17, 17, 17, 17, 16, 16]],
  ])("turns %j into %j", (votes, expected) => expect(percentages(votes)).toEqual(expected));
});

describe("applyResults", () => {
  const page: PollPage = { poll, results: results(5, 3, 1), vote: null, mine: false };
  it("takes newer results", () => expect(applyResults(page, results(6, 4, 1), false).results.total).toBe(5));
  it("ignores older results", () => expect(applyResults(page, results(4, 1, 0), false).results.total).toBe(4));
  it("never reopens a closed poll", () => {
    const closed = applyResults(page, results(6, 4, 1), true);
    expect(applyResults(closed, results(7, 4, 1), false).poll.closed).toBe(true);
  });
});

describe("findInsight", () => {
  it("finds a majority that expected to be a minority", () =>
    expect(findInsight(poll, results(1, 8, 2, 25.4))).toEqual({
      kind: "majority",
      text: "Yes",
      actual: 80,
      expected: 25,
    }));
  it("finds a minority that expected to be the majority", () =>
    expect(findInsight(poll, results(1, 3, 7, 64))).toEqual({ kind: "minority", text: "Yes", actual: 30, expected: 64 }));
  it("needs enough guesses", () => expect(findInsight(poll, results(1, 8, 2))).toBeNull());
  it("ignores an even split", () => expect(findInsight(poll, results(1, 5, 5, 20))).toBeNull());
  it("ignores a majority that expected one", () => expect(findInsight(poll, results(1, 8, 2, 70))).toBeNull());
});

describe("hero room", () => {
  const room = buildRoom();
  it("has 100 people with one place each", () => {
    expect(room).toHaveLength(PEOPLE);
    expect(new Set(room.map((p) => p.rank)).size).toBe(PEOPLE);
  });
  it("counts you among those who agree", () => {
    const you = room.filter((p) => p.you);
    expect(you).toHaveLength(1);
    expect(you[0]!.rank).toBeLessThan(AGREE);
  });
  it.each([0, 7, 10, 25, 78, 100])("outlines exactly %i seats", (n) => {
    const points = outline(n);
    const area = points.reduce((sum, [x, y], i) => {
      const [nx, ny] = points[(i + 1) % points.length]!;
      return sum + x * ny - nx * y;
    }, 0);
    expect(Math.abs(area / 2) * 100).toBeCloseTo(n);
  });
});

describe("watchSlow", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it("reports a request only while it is slow", async () => {
    let finish = () => {};
    const request = watchSlow(new Promise<void>((done) => (finish = done)));
    await vi.advanceTimersByTimeAsync(3900);
    expect(isSlow()).toBe(false);
    await vi.advanceTimersByTimeAsync(200);
    expect(isSlow()).toBe(true);
    finish();
    await request;
    expect(isSlow()).toBe(false);
  });

  it("recovers when a slow request fails", async () => {
    let fail: (error: Error) => void = () => {};
    const request = watchSlow(new Promise<void>((_, reject) => (fail = reject)));
    const failed = expect(request).rejects.toThrow("down");
    await vi.advanceTimersByTimeAsync(5000);
    expect(isSlow()).toBe(true);
    fail(new Error("down"));
    await failed;
    expect(isSlow()).toBe(false);
  });
});
