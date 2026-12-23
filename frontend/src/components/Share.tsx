import { QRCodeSVG } from "qrcode.react";
import { useState } from "react";

export function Share({ slug }: { slug: string }) {
  const url = `${window.location.origin}/p/${slug}`;
  const [status, setStatus] = useState("");

  async function copy() {
    try {
      await navigator.clipboard.writeText(url);
      setStatus("Link copied");
    } catch {
      setStatus("Couldn't copy. Select the link and copy it yourself.");
    }
  }

  return (
    <section className="share" aria-label="Share this poll">
      <QRCodeSVG value={url} size={168} marginSize={2} fgColor="#1D2352" title="QR code that opens this poll" />
      <div>
        <h2>Scan to vote</h2>
        <p className="share-link">{url.replace(/^https?:\/\//, "")}</p>
        <button type="button" className="button quiet" onClick={copy}>
          Copy link
        </button>
        <output className="note">{status}</output>
      </div>
    </section>
  );
}
