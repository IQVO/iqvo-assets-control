// The graph's one edge program (WebGL, sigma v3): a quadratic curve with an
// arrowhead at the target, drawn SOLID for synchronous calls (REST, MCP,
// A2A) and DASHED for asynchronous events (owner rule: the line says how the
// systems talk). Sigma's stock edge programs draw no dashes, hence this one;
// the curve maths follow @sigma/edge-curve.
//
// Per edge: `dashed` (0/1) and `flow` (0/1). A flowing edge (the focused
// neighbourhood, the hovered node's edges) animates in the direction of the
// call/flow from the shared clock `edgeClock.t` (seconds): its dashes march
// toward the target, and a solid edge stays solid with a bright pulse that
// travels along it. With prefers-reduced-motion the clock never advances.
import { EdgeProgram, type ProgramInfo } from "sigma/rendering";
import type { EdgeDisplayData, NodeDisplayData, RenderParams } from "sigma/types";
import { floatColor } from "sigma/utils";

/** Shared animation clock, in seconds, read by every edge program at render time. */
export const edgeClock = { t: 0 };

/** Dash pattern in CSS pixels (period, dash length) and flow speed in px/s. */
export const DASH = { period: 9, on: 5, speed: 26, pulse: 90, pulseLen: 22 };

/** Arrowhead size relative to the line thickness (sigma's defaults are 2.5 / 2). */
export const ARROW = { lengthToThickness: 4.2, widenessToThickness: 3.4, min: 6 };

const VERTEX = /* glsl */ `
attribute vec4 a_id;
attribute vec4 a_color;
attribute float a_direction;
attribute float a_thickness;
attribute vec2 a_source;
attribute vec2 a_target;
attribute float a_current;
attribute float a_curvature;
attribute float a_targetSize;
attribute float a_dashed;
attribute float a_flow;

uniform mat3 u_matrix;
uniform float u_sizeRatio;
uniform float u_pixelRatio;
uniform vec2 u_dimensions;
uniform float u_minEdgeThickness;
uniform float u_feather;
uniform float u_widenessToThicknessRatio;
uniform float u_arrowMin;

varying vec4 v_color;
varying float v_thickness;
varying float v_feather;
varying vec2 v_cpA;
varying vec2 v_cpB;
varying vec2 v_cpC;
varying float v_targetSize;
varying vec2 v_targetPoint;
varying float v_len;
varying float v_dashed;
varying float v_flow;

const float bias = 255.0 / 254.0;
const float epsilon = 0.7;

vec2 clipspaceToViewport(vec2 pos, vec2 dimensions) {
  return vec2((pos.x + 1.0) * dimensions.x / 2.0, (pos.y + 1.0) * dimensions.y / 2.0);
}
vec2 viewportToClipspace(vec2 pos, vec2 dimensions) {
  return vec2(pos.x / dimensions.x * 2.0 - 1.0, pos.y / dimensions.y * 2.0 - 1.0);
}

void main() {
  vec2 position = a_source * max(0.0, a_current) + a_target * max(0.0, 1.0 - a_current);
  position = (u_matrix * vec3(position, 1)).xy;
  vec2 source = (u_matrix * vec3(a_source, 1)).xy;
  vec2 target = (u_matrix * vec3(a_target, 1)).xy;
  vec2 viewportPosition = clipspaceToViewport(position, u_dimensions);
  vec2 viewportSource = clipspaceToViewport(source, u_dimensions);
  vec2 viewportTarget = clipspaceToViewport(target, u_dimensions);

  vec2 delta = viewportTarget.xy - viewportSource.xy;
  float len = max(length(delta), 0.0001);
  vec2 normal = vec2(-delta.y, delta.x) * a_direction;
  vec2 unitNormal = normal / len;
  float boundingBoxThickness = len * a_curvature;

  float curveThickness = max(u_minEdgeThickness, a_thickness / u_sizeRatio);
  v_thickness = curveThickness * u_pixelRatio;
  v_feather = u_feather;

  v_cpA = viewportSource;
  v_cpB = 0.5 * (viewportSource + viewportTarget) + unitNormal * a_direction * boundingBoxThickness;
  v_cpC = viewportTarget;
  // arc length of the quadratic curve, approximated by the mean of chord and control polygon
  v_len = 0.5 * (len + length(v_cpB - v_cpA) + length(v_cpC - v_cpB));

  float wide = max(curveThickness * u_widenessToThicknessRatio, u_arrowMin);
  vec2 viewportOffsetPosition = viewportPosition + unitNormal * (boundingBoxThickness / 2.0 + sign(boundingBoxThickness) * (wide + epsilon)) * max(0.0, a_direction);
  gl_Position = vec4(viewportToClipspace(viewportOffsetPosition, u_dimensions), 0, 1);

  v_targetSize = a_targetSize * u_pixelRatio / u_sizeRatio;
  v_targetPoint = viewportTarget;
  v_dashed = a_dashed;
  v_flow = a_flow;

  #ifdef PICKING_MODE
  v_color = a_id;
  #else
  v_color = a_color;
  #endif
  v_color.a *= bias;
}
`;

const FRAGMENT = /* glsl */ `
precision highp float;

varying vec4 v_color;
varying float v_thickness;
varying float v_feather;
varying vec2 v_cpA;
varying vec2 v_cpB;
varying vec2 v_cpC;
varying float v_targetSize;
varying vec2 v_targetPoint;
varying float v_len;
varying float v_dashed;
varying float v_flow;

uniform float u_lengthToThicknessRatio;
uniform float u_widenessToThicknessRatio;
uniform float u_arrowMin;
uniform float u_pixelRatio;
uniform float u_time;
uniform vec4 u_dash;   // period, on, speed, unused (CSS px, px/s)
uniform vec2 u_pulse;  // spacing, length (CSS px)

float det(vec2 a, vec2 b) { return a.x * b.y - b.x * a.y; }

// closest point of the quadratic Bezier (b0, b1, b2 relative to the fragment) and its parameter t
vec3 closest(vec2 b0, vec2 b1, vec2 b2) {
  float a = det(b0, b2), b = 2.0 * det(b1, b0), d = 2.0 * det(b2, b1);
  float f = b * d - a * a;
  vec2 d21 = b2 - b1, d10 = b1 - b0, d20 = b2 - b0;
  vec2 gf = 2.0 * (b * d21 + d * d10 + a * d20);
  gf = vec2(gf.y, -gf.x);
  vec2 pp = -f * gf / dot(gf, gf);
  vec2 d0p = b0 - pp;
  float ap = det(d0p, d20), bp = 2.0 * det(d10, d0p);
  float t = clamp((ap + bp) / (2.0 * a + b + d), 0.0, 1.0);
  return vec3(mix(mix(b0, b1, t), mix(b1, b2, t), t), t);
}

const vec4 transparent = vec4(0.0, 0.0, 0.0, 0.0);

void main(void) {
  vec3 c = closest(v_cpA - gl_FragCoord.xy, v_cpB - gl_FragCoord.xy, v_cpC - gl_FragCoord.xy);
  float dist = length(c.xy);
  float thickness = v_thickness;

  float distToTarget = length(gl_FragCoord.xy - v_targetPoint);
  float arrowLength = max(thickness * u_lengthToThicknessRatio, u_arrowMin * u_pixelRatio);
  float arrowWide = max(thickness * u_widenessToThicknessRatio, u_arrowMin * 0.8 * u_pixelRatio);
  float targetArrowLength = v_targetSize + arrowLength;
  bool inArrow = distToTarget < targetArrowLength;
  if (inArrow) {
    thickness = (distToTarget - v_targetSize) / arrowLength * arrowWide;
  }

  float halfThickness = thickness / 2.0;
  if (dist >= halfThickness) {
    gl_FragColor = transparent;
    return;
  }
  #ifdef PICKING_MODE
  gl_FragColor = v_color;
  #else
  vec4 color = v_color;
  // position along the curve in CSS px from the source; flowing edges shift by the clock
  float along = c.z * v_len / u_pixelRatio - u_time * u_dash.z * v_flow;
  if (v_dashed > 0.5 && !inArrow) {
    float m = mod(along, u_dash.x);
    // soft dash ends (about one CSS px)
    float on = 1.0 - smoothstep(u_dash.y - 0.6, u_dash.y + 0.6, m);
    on = max(on, 1.0 - smoothstep(0.0, 0.6, u_dash.x - m));
    if (on <= 0.01) {
      gl_FragColor = transparent;
      return;
    }
    color.a *= on;
  } else if (v_flow > 0.5 && !inArrow) {
    // a solid edge stays solid: a bright pulse travels along it
    float m = mod(along, u_pulse.x);
    float p = smoothstep(0.0, u_pulse.y * 0.5, m) * (1.0 - smoothstep(u_pulse.y * 0.5, u_pulse.y, m));
    color = vec4(mix(color.rgb, vec3(1.0), 0.65 * p), min(1.0, color.a + 0.35 * p));
  }
  float t = smoothstep(halfThickness - v_feather, halfThickness, dist);
  vec4 outColor = mix(color, transparent, t);
  // sigma blends with (ONE, ONE_MINUS_SRC_ALPHA): premultiplied alpha, or faded edges would glow
  gl_FragColor = vec4(outColor.rgb * outColor.a, outColor.a);
  #endif
}
`;

// WebGL enums as numbers: the module also loads where WebGLRenderingContext is undefined (tests)
const UNSIGNED_BYTE = 0x1401;
const FLOAT = 0x1406;
const TRIANGLES = 0x0004;
const UNIFORMS = [
  "u_matrix",
  "u_sizeRatio",
  "u_dimensions",
  "u_pixelRatio",
  "u_feather",
  "u_minEdgeThickness",
  "u_lengthToThicknessRatio",
  "u_widenessToThicknessRatio",
  "u_arrowMin",
  "u_time",
  "u_dash",
  "u_pulse",
] as const;

export type FlowEdgeData = EdgeDisplayData & { curvature?: number; dashed?: number; flow?: number };

export class FlowEdgeProgram extends EdgeProgram<(typeof UNIFORMS)[number]> {
  getDefinition() {
    return {
      VERTICES: 6,
      VERTEX_SHADER_SOURCE: VERTEX,
      FRAGMENT_SHADER_SOURCE: FRAGMENT,
      METHOD: TRIANGLES,
      UNIFORMS,
      ATTRIBUTES: [
        { name: "a_source", size: 2, type: FLOAT },
        { name: "a_target", size: 2, type: FLOAT },
        { name: "a_targetSize", size: 1, type: FLOAT },
        { name: "a_thickness", size: 1, type: FLOAT },
        { name: "a_curvature", size: 1, type: FLOAT },
        { name: "a_dashed", size: 1, type: FLOAT },
        { name: "a_flow", size: 1, type: FLOAT },
        { name: "a_color", size: 4, type: UNSIGNED_BYTE, normalized: true },
        { name: "a_id", size: 4, type: UNSIGNED_BYTE, normalized: true },
      ],
      CONSTANT_ATTRIBUTES: [
        { name: "a_current", size: 1, type: FLOAT },
        { name: "a_direction", size: 1, type: FLOAT },
      ],
      CONSTANT_DATA: [
        [0, 1],
        [0, -1],
        [1, 1],
        [0, -1],
        [1, 1],
        [1, -1],
      ],
    };
  }

  processVisibleItem(edgeIndex: number, startIndex: number, sourceData: NodeDisplayData, targetData: NodeDisplayData, data: EdgeDisplayData) {
    const d = data as FlowEdgeData;
    const a = this.array;
    let i = startIndex;
    a[i++] = sourceData.x;
    a[i++] = sourceData.y;
    a[i++] = targetData.x;
    a[i++] = targetData.y;
    a[i++] = targetData.size;
    a[i++] = d.size || 1;
    a[i++] = d.curvature ?? 0.08;
    a[i++] = d.dashed ? 1 : 0;
    a[i++] = d.flow ? 1 : 0;
    a[i++] = floatColor(d.color);
    a[i++] = edgeIndex;
  }

  setUniforms(params: RenderParams, { gl, uniformLocations: u }: ProgramInfo) {
    gl.uniformMatrix3fv(u.u_matrix, false, params.matrix);
    gl.uniform1f(u.u_pixelRatio, params.pixelRatio);
    gl.uniform1f(u.u_sizeRatio, params.sizeRatio);
    gl.uniform1f(u.u_feather, params.antiAliasingFeather);
    gl.uniform2f(u.u_dimensions, params.width * params.pixelRatio, params.height * params.pixelRatio);
    gl.uniform1f(u.u_minEdgeThickness, params.minEdgeThickness);
    gl.uniform1f(u.u_lengthToThicknessRatio, ARROW.lengthToThickness);
    gl.uniform1f(u.u_widenessToThicknessRatio, ARROW.widenessToThickness);
    gl.uniform1f(u.u_arrowMin, ARROW.min);
    gl.uniform1f(u.u_time, edgeClock.t);
    gl.uniform4f(u.u_dash, DASH.period, DASH.on, DASH.speed, 0);
    gl.uniform2f(u.u_pulse, DASH.pulse, DASH.pulseLen);
  }
}

/** Exported for tests: the GLSL sources must keep the dash and arrow logic. */
export const SHADERS = { VERTEX, FRAGMENT };
