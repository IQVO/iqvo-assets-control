#!/usr/bin/env node
// Fails when src/api/types.ts is not what openapi-typescript generates from
// ../apis/openapi.yaml today (run `npm run gen:types` and commit). The UI codes
// against the generated types, so a contract change that is not regenerated
// is caught in CI instead of at runtime.
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const tmp = path.join(fs.mkdtempSync(path.join(os.tmpdir(), "iac-types-")), "types.ts");
execFileSync("npx", ["openapi-typescript", "../apis/openapi.yaml", "--root-types", "--root-types-no-schema-prefix", "-o", tmp], { cwd: ROOT, stdio: ["ignore", "ignore", "inherit"] });
const want = fs.readFileSync(tmp, "utf8");
const have = fs.readFileSync(path.join(ROOT, "src/api/types.ts"), "utf8");
if (want !== have) {
  console.error("check-types: src/api/types.ts is stale against apis/openapi.yaml — run `npm run gen:types` and commit the result");
  process.exit(1);
}
console.log("check-types: src/api/types.ts matches apis/openapi.yaml");
