import { Link } from "react-router";
import { DemoButton } from "../components/DemoButton";
import { DemoRooms } from "../components/DemoRooms";
import { useAuth } from "../lib/auth";
import { Hero } from "../room/Hero";

export function Landing() {
  const { user } = useAuth();
  const create = user ? "/new" : "/signup";
  return (
    <>
      <title>Trustflo: live polls that show what the room assumed</title>
      <Hero
        actions={
          <div className="actions">
            <DemoButton className="button bright" />
            <Link className="button ghost" to={create}>
              Create a poll
            </Link>
          </div>
        }
      />
      <section className="page how">
        <h2>Run one in about a minute</h2>
        <ol>
          <li>
            <h3>Ask</h3>
            <p>Write a question with two to six answers. Set a closing time if you want one.</p>
          </li>
          <li>
            <h3>Share</h3>
            <p>Send the link or show the QR code. Voters don&rsquo;t need an account.</p>
          </li>
          <li>
            <h3>Watch</h3>
            <p>Votes appear as they&rsquo;re cast. So does the gap between what people think and what they expected.</p>
          </li>
        </ol>
      </section>
      <section className="page closing">
        <h2>See it from a voter&rsquo;s seat</h2>
        <p>Pick a question. Each room has a simulated crowd, so you can try the whole thing on your own.</p>
        <DemoRooms />
        <div className="actions">
          <Link className="button quiet" to={create}>
            Create a poll
          </Link>
        </div>
      </section>
    </>
  );
}
