// Layout worker: positions computed off the main thread (see layout.ts).
import { computePositions, type LayoutInput } from "./layout";

const ctx = self as unknown as Worker;

ctx.onmessage = (e: MessageEvent<{ id: number; input: LayoutInput }>) => {
  try {
    const pos = computePositions(e.data.input);
    ctx.postMessage({ id: e.data.id, pos });
  } catch (err) {
    ctx.postMessage({ id: e.data.id, error: (err as Error).message });
  }
};
