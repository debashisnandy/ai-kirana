import { readFileSync } from "node:fs";
import { resolve } from "node:path";

export function example<T>(name: string): T {
  return JSON.parse(
    readFileSync(
      resolve(
        process.env.GALLA_V4_FIXTURES ??
          "../backend/internal/contract/v4/examples",
        `${name}.json`,
      ),
      "utf8",
    ),
  ) as T;
}
