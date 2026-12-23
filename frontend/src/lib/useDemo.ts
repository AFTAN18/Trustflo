import { useState } from "react";
import { useNavigate } from "react-router";
import { api, messageOf, type DemoRoom } from "./api";

/** Opens a demo room and goes to it. */
export function useDemo() {
  const navigate = useNavigate();
  const [opening, setOpening] = useState<DemoRoom | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function open(room: DemoRoom) {
    setOpening(room);
    setError(null);
    try {
      const poll = await api.demo(room);
      await navigate(`/p/${poll.slug}`);
    } catch (e) {
      setError(messageOf(e));
      setOpening(null);
    }
  }
  return { open, opening, error };
}
