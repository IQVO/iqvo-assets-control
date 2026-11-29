// Layout worker: force (ForceAtlas2 + noverlap) and dagre layouts off the
// main thread (see layout.ts). Answers with one transferable Float32Array.
import { packPositions, runLayout, type LayoutRequest } from "./layout";

const ctx = self as unknown as Worker;

ctx.onmessage = (e: MessageEvent<{ id: number; req: LayoutRequest }>) => {
  const { id, req } = e.data;
  runLayout(req)
    .then((pos) => {
      const xy = packPositions(pos, req.input.nodes.map((n) => n.id));
      ctx.postMessage({ id, xy }, [xy.buffer]);
    })
    .catch((err: Error) => ctx.postMessage({ id, error: err.message }));
};
