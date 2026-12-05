// Splits a message description into a BUSINESS part (what happened, in domain
// words) and a TECHNICAL part (Kafka keys, payload fields, outbox ordering,
// migrations, ADR references). Producers write ONE free-text description per
// message, so there is no structure to read: the split is by sentence, with a
// closed list of technical markers. It never drops or rewrites text; every
// sentence lands on exactly one side, and a description with nothing technical
// stays whole (`technical` empty).

export type SplitDescription = {
  /** Plain-language sentences, in their original order. */
  business: string[];
  /** Implementation sentences, in their original order. */
  technical: string[];
  /** ADR references lifted out of the first sentence's parentheses ("ADR 0024 decision 3"). */
  decisions: string[];
};

// A sentence is technical when it names how the message travels or is stored,
// not what it means.
const TECHNICAL: RegExp[] = [
  /\bADR\s*\d+/i,
  /\bmigrations?\s+\d+/i,
  /\bKafka\b/i,
  /\boutbox\b/i,
  /\bCloudEvents?\b/i,
  /\bdata\.[a-z_]+/i,
  /\b(same|one) transaction\b/i,
  /\bdataschema\b|\bpayload\b|\bpartition\b|\bidempoten|\bbackfill/i,
  /^`type`\s*=/,
];

/** Sentence boundaries outside backticks and parentheses ("... ). Next ..." splits, "(e.g. x)" does not). */
export function sentences(text: string): string[] {
  const out: string[] = [];
  let cur = "";
  let tick = false;
  let depth = 0;
  const t = text.replace(/\s+/g, " ").trim();
  for (let i = 0; i < t.length; i++) {
    const c = t[i];
    cur += c;
    if (c === "`") tick = !tick;
    else if (!tick && c === "(") depth++;
    else if (!tick && c === ")") depth = Math.max(0, depth - 1);
    else if (!tick && depth === 0 && /[.!?]/.test(c) && t[i + 1] === " " && /[A-Z`]/.test(t[i + 2] ?? "")) {
      out.push(cur.trim());
      cur = "";
    }
  }
  if (cur.trim()) out.push(cur.trim());
  return out;
}

const DECISION = /\s*\((ADR\s*\d+[^)]*)\)/gi;

export function splitDescription(text: string | undefined): SplitDescription {
  const all = text ? sentences(text) : [];
  const business: string[] = [];
  const technical: string[] = [];
  const decisions: string[] = [];
  all.forEach((s, i) => {
    if (i === 0) {
      // The first sentence is the trigger ("Raised when ..."): always business; its ADR references move aside.
      const lifted = s.replace(DECISION, (_m, adr: string) => (decisions.push(adr.trim()), ""));
      business.push(lifted);
    } else if (TECHNICAL.some((re) => re.test(s))) technical.push(s);
    else business.push(s);
  });
  return { business, technical, decisions };
}

/** Splits a sentence into text and inline-code runs (`x` -> code) for rendering. */
export function codeRuns(s: string): { code: boolean; text: string }[] {
  return s
    .split(/(`[^`]+`)/)
    .filter(Boolean)
    .map((p) => (p.startsWith("`") && p.endsWith("`") && p.length > 2 ? { code: true, text: p.slice(1, -1) } : { code: false, text: p }));
}
