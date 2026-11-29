// zod without its JIT (ADR 0008): zod probes `new Function("")` the first time it parses an object
// schema, and under the CSP (no 'unsafe-eval') the refused probe is still a reported violation.
// Imported before the a2a-editor, so the flag is set before any of its schemas runs.
import { config } from "zod";

config({ jitless: true });
