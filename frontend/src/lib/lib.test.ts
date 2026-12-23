import { describe, expect, it } from "vitest";
import { AGREE, buildRoom, outline, PEOPLE } from "../room/layout";
import type { Poll, PollPage, Results } from "./api";
import { hiddenMajority } from "./insight";
import { percentages } from "./percent";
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

describe("hiddenMajority", () => {
  it("finds a majority that expected to be a minority", () =>
    expect(hiddenMajority(poll, results(1, 8, 2, 25.4))).toEqual({ text: "Yes", actual: 80, expected: 25 }));
  it("needs enough guesses", () => expect(hiddenMajority(poll, results(1, 8, 2))).toBeNull());
  it("needs a real majority", () => expect(hiddenMajority(poll, results(1, 5, 5, 20))).toBeNull());
  it("needs low expectations", () => expect(hiddenMajority(poll, results(1, 8, 2, 70))).toBeNull());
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
