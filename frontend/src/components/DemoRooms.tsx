import type { DemoRoom } from "../lib/api";
import { useDemo } from "../lib/useDemo";

const ROOMS: { id: DemoRoom; question: string; hint: string }[] = [
  {
    id: "quiet",
    question: "Have you ever stayed quiet because you thought everyone else understood?",
    hint: "Two answers, one quiet crowd",
  },
  { id: "phone", question: "Could you go a whole day without your phone?", hint: "Two very confident sides" },
  { id: "learn", question: "How do you learn something new best?", hint: "Four answers" },
];

export function DemoRooms() {
  const { open, opening, error } = useDemo();
  return (
    <>
      <ul className="rooms">
        {ROOMS.map((room) => (
          <li key={room.id}>
            <button type="button" onClick={() => open(room.id)} disabled={opening !== null}>
              <span className="room-question">{room.question}</span>
              <span className="room-hint">{opening === room.id ? "Opening the room…" : room.hint}</span>
            </button>
          </li>
        ))}
      </ul>
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
    </>
  );
}
