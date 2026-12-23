import { useMotionValueEvent, useReducedMotion, useScroll, useSpring } from "motion/react";
import { useRef, useState, type ReactNode } from "react";
import { GuessSlider } from "../components/GuessSlider";
import { AGREE } from "./layout";
import { LIGHTS_ON, RoomCanvas } from "./RoomCanvas";

/** The opening story: a dark room, your guess, then the lights come on. */
export function Hero({ actions }: { actions: ReactNode }) {
  const ref = useRef<HTMLElement>(null);
  const still = useReducedMotion() ?? false;
  const [guess, setGuess] = useState(25);
  const [lit, setLit] = useState(false);
  const { scrollYProgress } = useScroll({ target: ref, offset: ["start start", "end end"] });
  const progress = useSpring(scrollYProgress, { stiffness: 140, damping: 28, restDelta: 0.0005 });
  useMotionValueEvent(progress, "change", (p) => setLit(p > LIGHTS_ON));

  const off = AGREE - guess;
  const verdict =
    off === 0
      ? "Exactly right. Most rooms aren't."
      : `You were ${Math.abs(off)} ${off > 0 ? "short" : "over"}.`;

  return (
    <section
      ref={ref}
      className={`hero ${still ? "hero-still" : ""}`}
      data-lights={lit || still ? "on" : "off"}
      aria-label="How Trustflo works"
    >
      <div className="hero-stage">
        <RoomCanvas progress={progress} guess={guess} still={still} />
      </div>
      <div className="hero-story">
        <div className="hero-step">
          <h1>You&rsquo;re probably not the only one</h1>
          <p>
            Trustflo is a live poll that shows what everyone thinks, and what they wrongly assumed about each other.
          </p>
          {actions}
        </div>
        <div className="hero-step">
          <h2>How many of these 100 people feel the same as you?</h2>
          <GuessSlider value={guess} onChange={setGuess} label="Your guess" unit="people" />
        </div>
        <div className="hero-step">
          <h2>
            You guessed {guess}. It was {AGREE}.
          </h2>
          <p>
            {verdict} A normal poll shows you the {AGREE}. Trustflo shows the distance between what people think and
            what they assume.
          </p>
          <p className="note">This room is an example. Try a live one below.</p>
        </div>
      </div>
    </section>
  );
}
