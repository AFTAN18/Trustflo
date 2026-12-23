# Trustflo design

One idea runs through the whole product: **a room of people seen from above.** At first they all face away. When
someone turns out to agree with you, they turn around.

## Principles

1. **The room is the only decoration.** The same small figures appear in the hero, the reveal and the results.
   Everything around them stays plain.
2. **One figure means something.** In results, 100 figures stand for 100% of voters.
3. **Lights on means the truth is out.** The hero starts dark and turns light at the reveal, once.
4. **Motion answers a question.** Figures move when a vote arrives or a result is revealed, not for show.
5. **Say it plainly.** Short sentences, sentence case, and buttons that say what they do.

## Colour

| Name | Value | Used for |
|---|---|---|
| Indigo | `#1D2352` | Text, main buttons, the dark room |
| Paper | `#EDF0F7` | Page background |
| Haze | `#A9B1CC` | People we know nothing about yet |
| Marigold | `#FFB31A` | People who agree with you, and the leading fill. Never used for text on light backgrounds. |
| Rose | `#C2255C` | Your guess, everywhere it appears |
| White | `#FFFFFF` | Fields and the ballot |

Colour is never the only signal. Figures also turn around, and every number is written out.

## Type

**Anek Latin** for everything. It is drawn by Ek Type in Mumbai, varies in both width and weight, and has matching
Tamil and Devanagari designs if we add those languages.

- Headlines: weight 700, width 88%, tight line height
- Body: weight 400, width 100%, 18px
- Numbers in results: weight 700, tabular figures, so they don't jump as votes arrive

## Hero

The page has three stops while the room stays fixed behind them:

1. **Dark room.** 100 people face away. One is lit: you.
2. **Your guess.** A slider asks how many of the 100 feel the same.
3. **Lights on.** 78 people turn around, then everyone lines up into a countable block with your guess marked.

The numbers are an example and the page says so.

With reduced motion turned on, nothing scrolls or spins. The final arrangement is shown straight away.

## Accessibility

- Text contrast of at least 4.5:1
- Everything works by keyboard, with a visible focus outline
- The canvas is hidden from screen readers and the same facts are given as text
- Live results are announced at most every few seconds, not on every vote
- Touch targets are at least 44px high

## References

These shaped the thinking. No code or artwork was copied.

- [You Draw It, New York Times, 2015](https://flowingdata.com/2015/05/28/compare-your-curve-to-reality-for-income-percentile-versus-college-attendance/):
  guess first, then see the answer
- [The Wisdom and/or Madness of Crowds, Nicky Case](https://ncase.me/crowds/): people as simple shapes that carry an idea
- [Marathon storyboard, ApexCharts](https://apexcharts.com/samples/vanilla-js/unit/marathon-storyboard.html): the same
  figures persist from scattered crowd to chart
