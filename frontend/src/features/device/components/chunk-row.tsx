import { formatBytes, formatDurationSec } from "@/lib/helpers";
import type { ChunkItem } from "@/lib/types";

export function ChunkRow({ chunk }: { chunk: ChunkItem }) {
  return (
    <div
      className="card"
      style={{
        display: "flex",
        justifyContent: "space-between",
        gap: 10,
        flexWrap: "wrap",
      }}
    >
      <span>
        <b>#{chunk.seq}</b> • {new Date(chunk.startedAt).toLocaleTimeString()} •{" "}
        {formatDurationSec(chunk.durationSec)} • {formatBytes(chunk.size)}
      </span>
      <span
        className={
          "badge " +
          (chunk.status === "uploaded"
            ? "badge--green"
            : chunk.status === "failed"
              ? "badge--red"
              : "")
        }
      >
        {chunk.status}
      </span>
    </div>
  );
}
