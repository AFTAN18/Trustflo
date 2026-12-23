import { useMotionValueEvent, type MotionValue } from "motion/react";
import { useCallback, useEffect, useMemo, useRef } from "react";
import { AGREE, buildRoom, outline, type Person } from "./layout";

const clamp = (n: number) => Math.min(1, Math.max(0, n));
const ease = (t: number) => t * t * (3 - 2 * t);
const mix = (a: number, b: number, t: number) => a + (b - a) * t;

/** Scroll positions, from 0 to 1, where each part of the story happens. */
export const LIGHTS_ON = 0.68;
const TURN = [0.66, 0.8] as const;
const SIT = [0.8, 0.98] as const;

type Rgb = readonly [number, number, number];
const HAZE_DARK: Rgb = [92, 100, 152];
const HAZE_LIGHT: Rgb = [169, 177, 204];
const MARIGOLD: Rgb = [255, 179, 26];
const ROSE = "#C2255C";
const ROSE_ON_DARK = "#FF7FA9";

const blend = (a: Rgb, b: Rgb, t: number, shade = 1) =>
  `rgb(${a.map((v, i) => Math.round(mix(v, b[i]!, t) * shade)).join(" ")})`;

/** How far person number `i` is through a phase, each starting a little after the last. */
function stagger(progress: number, [from, to]: readonly [number, number], i: number) {
  const phase = (progress - from) / (to - from);
  return ease(clamp(phase * 1.8 - (i / 100) * 0.8));
}

function drawPerson(ctx: CanvasRenderingContext2D, size: number, angle: number, head: string, body: string) {
  ctx.rotate(angle);
  ctx.fillStyle = body;
  ctx.beginPath();
  ctx.ellipse(0, size * 0.12, size, size * 0.52, 0, 0, Math.PI * 2);
  ctx.fill();
  ctx.fillStyle = head;
  ctx.beginPath();
  ctx.arc(0, -size * 0.12, size * 0.52, 0, Math.PI * 2);
  ctx.fill();
  // A small nose shows which way they face.
  ctx.beginPath();
  ctx.arc(0, -size * 0.66, size * 0.1, 0, Math.PI * 2);
  ctx.fill();
}

type Props = { progress: MotionValue<number>; guess: number; still: boolean };

export function RoomCanvas({ progress, guess, still }: Props) {
  const ref = useRef<HTMLCanvasElement>(null);
  const crowd = useMemo<Person[]>(() => buildRoom(), []);

  const draw = useCallback(() => {
    const canvas = ref.current;
    const ctx = canvas?.getContext("2d");
    if (!canvas || !ctx) return;
    const ratio = Math.min(window.devicePixelRatio || 1, 2);
    const width = canvas.clientWidth;
    const height = canvas.clientHeight;
    if (canvas.width !== Math.round(width * ratio) || canvas.height !== Math.round(height * ratio)) {
      canvas.width = Math.round(width * ratio);
      canvas.height = Math.round(height * ratio);
    }
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);

    const p = still ? 1 : progress.get();
    const lights = ease(clamp((p - LIGHTS_ON) / 0.06));
    const seated = clamp((p - SIT[0]) / (SIT[1] - SIT[0]));

    // The tidy block is a square. The loose crowd fills the whole area.
    const block = Math.min(width, height) * 0.86;
    const left = (width - block) / 2;
    const top = (height - block) / 2;
    const size = Math.min(block / 27, 19);
    const pad = size * 1.5;
    const guessing = clamp((p - 0.26) / 0.1) * (1 - clamp((p - 0.62) / 0.05));

    for (const person of crowd) {
      const agrees = person.rank < AGREE;
      const turn = person.you ? 1 : agrees ? stagger(p, TURN, person.rank) : 0;
      const sit = stagger(p, SIT, person.rank);
      const x = mix(mix(pad, width - pad, person.loose.x), left + person.seat.x * block, sit);
      const y = mix(mix(pad, height - pad, person.loose.y), top + person.seat.y * block, sit);
      const scale = person.you ? mix(1.3, 1, sit) : 1;
      const haze = HAZE_DARK.map((v, i) => mix(v, HAZE_LIGHT[i]!, lights)) as unknown as Rgb;

      ctx.save();
      ctx.translate(x, y);
      if (person.you && sit < 1) {
        // Light falls on you while the rest of the room is dark.
        const glow = ctx.createRadialGradient(0, 0, 0, 0, 0, size * 5.5);
        glow.addColorStop(0, `rgb(255 179 26 / ${0.34 * (1 - lights)})`);
        glow.addColorStop(1, "rgb(255 179 26 / 0)");
        ctx.fillStyle = glow;
        ctx.fillRect(-size * 6, -size * 6, size * 12, size * 12);
      }
      if (guessing > 0 && person.rank < guess) {
        ctx.globalAlpha = guessing;
        ctx.strokeStyle = ROSE_ON_DARK;
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.arc(0, 0, size * scale * 1.32, 0, Math.PI * 2);
        ctx.stroke();
        ctx.globalAlpha = 1;
      }
      drawPerson(
        ctx,
        size * scale,
        mix(mix(person.away, 0, sit), Math.PI, turn),
        blend(haze, MARIGOLD, turn),
        blend(haze, MARIGOLD, turn, 0.8),
      );
      ctx.restore();
    }

    if (seated > 0.7) {
      const points = outline(guess);
      ctx.globalAlpha = ease((seated - 0.7) / 0.3);
      ctx.strokeStyle = ROSE;
      ctx.lineWidth = 3;
      ctx.lineJoin = "round";
      ctx.beginPath();
      points.forEach(([x, y], i) => {
        const at = [left + x * block, top + y * block] as const;
        if (i === 0) ctx.moveTo(...at);
        else ctx.lineTo(...at);
      });
      ctx.closePath();
      ctx.stroke();
      ctx.globalAlpha = 1;
    }
  }, [crowd, guess, progress, still]);

  useMotionValueEvent(progress, "change", draw);
  useEffect(() => {
    draw();
    const observer = new ResizeObserver(draw);
    if (ref.current) observer.observe(ref.current);
    return () => observer.disconnect();
  }, [draw]);

  return <canvas ref={ref} className="room-canvas" aria-hidden="true" />;
}
