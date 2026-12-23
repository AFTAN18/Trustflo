import { Link } from "react-router";
import { Notice } from "../components/Notice";

export function NotFound() {
  return (
    <Notice title="This page doesn't exist" message="The link may be incomplete or out of date.">
      <Link className="button" to="/">
        Go to the home page
      </Link>
    </Notice>
  );
}
