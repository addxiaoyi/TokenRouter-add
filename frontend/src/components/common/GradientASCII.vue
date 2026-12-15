<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch, type CSSProperties } from 'vue'
import { observeReducedMotion, observeVisualActivity } from '@/utils/visualActivity'

// GradientASCII.vue implements the React Bits shader pipeline, rendering field,
// glyph, halo, and composite passes while retaining theme and interaction settings.
// WebGL compiles each stage for independent shader workloads and samples each
// monospaced character through a 60-by-100 atlas cell; the 2D fallback reproduces
// those field tones and glyph bounds when WebGL is unavailable. Both renderers
// share the same visibility, reduced-motion, opacity, and setup rules, preventing
// unsupported devices from replacing the intended artwork with a text overlay.

// The WebGL font atlas refreshes after font loading completes; cleanup retires the
// active path's observers and GPU resources, and pending callbacks cannot revive it.
//
// Viewport intersection and document visibility admit frames for either renderer.
// Each path owns its animation handle, observers, input listeners, and canvas
// sizing, while the WebGL path additionally owns shader programs, glyph textures,
// and render targets. Leaving view cancels scheduled work; re-entry starts with a
// fresh clock. Reduced motion retains one static render, and unmount releases the
// active renderer's resources without relying on pending font loading. A separate
// canvas keeps 2D drawing available when WebGL has already claimed its surface
// before shader initialization fails.

export type GradientASCIIShape = 'horizon' | 'pinch' | 'rise' | 'eclipse'

export type GradientASCIIClickEffect = 'wave' | 'burst' | 'none'

// GradientASCIIProps configures the light field, glyph appearance, and interaction limits.
export interface GradientASCIIProps {
  colors?: string[]
  shape?: GradientASCIIShape
  characters?: string
  cellSize?: number
  density?: number
  glyphOpacity?: number
  glow?: number
  depthOfField?: number
  flicker?: number
  softness?: number
  scale?: number
  flow?: number
  speed?: number
  gradientOpacity?: number
  grain?: number
  variation?: number
  mouseInteraction?: boolean
  scrambleRadius?: number
  clickEffect?: GradientASCIIClickEffect
  intro?: boolean
  lightMode?: boolean
  ignoreReducedMotion?: boolean
  // An omitted family uses the container's inherited application font when the
  // canvas builds its glyph atlas, keeping artwork consistent with surrounding text.
  fontFamily?: string
  dpr?: number
  maxFps?: number
  className?: string
  style?: CSSProperties
}

// Settings holds normalized renderer options and the resolved glyph atlas font.
type Settings = {
  colors: string[]
  shape: number
  characters: string
  cellSize: number
  density: number
  glyphOpacity: number
  glow: number
  depthOfField: number
  flicker: number
  softness: number
  scale: number
  flow: number
  speed: number
  gradientOpacity: number
  grain: number
  variation: number
  mouseInteraction: boolean
  scrambleRadius: number
  clickEffect: number
  intro: boolean
  lightMode: boolean
  fontFamily: string // Resolved glyph atlas family.
  dpr?: number
  maxFps: number
}

type Program = { program: WebGLProgram; uniforms: Record<string, WebGLUniformLocation | null> }

type Target = {
  textures: (WebGLTexture | null)[]
  framebuffer: WebGLFramebuffer | null
  width: number
  height: number
}

type Atlas = { texture: WebGLTexture | null; count: number; grid: number[] }

type Point = { x: number; y: number; age: number }

// FallbackField retains the separate palette tones and reveal used by the GPU field pass.
type FallbackField = { first: number; second: number; blend: number; order: number }

const MAX_COLORS = 8
const MAX_CLICKS = 4
const MAX_TRAIL = 24
const CLICK_LIFE = 1.2
const TRAIL_LIFE = 0.7
const TRAIL_STEP = 0.015
const INTRO_SECONDS = 2.4
const ATLAS_CELL_W = 60
const ATLAS_CELL_H = 100
const ATLAS_COLUMNS = 16
const FONT_SCALE = 0.78
const DEFAULT_COLORS = ['#1e3fd8', '#f6f8ff', '#a5d8ff', '#38bdf8']
const DEFAULT_CHARACTERS = ' =+xX0S8#@'
const SHAPES: Record<string, number> = { horizon: 0, pinch: 1, rise: 2, eclipse: 3 }
const CLICK_EFFECTS: Record<string, number> = { none: 0, wave: 1, burst: 2 }

const VERTEX = `#version 300 es
out vec2 vUv;
void main() {
  vec2 p = vec2(float((gl_VertexID << 1) & 2), float(gl_VertexID & 2));
  vUv = p;
  gl_Position = vec4(p * 2.0 - 1.0, 0.0, 1.0);
}`

const COMMON = `
float hash12(vec2 p) {
  vec3 q = fract(vec3(p.xyx) * 0.1031);
  q += dot(q, q.yzx + 33.33);
  return fract((q.x + q.y) * q.z);
}
`

const FIELD = `#version 300 es
precision highp float;
precision highp int;
uniform float uAspect;
uniform float uTime;
uniform int uShape;
uniform vec3 uRamp[8];
uniform int uCount;
uniform float uScale;
uniform float uSoftness;
uniform float uFlow;
uniform vec2 uSeed;
uniform vec4 uTrail[24];
uniform float uRadius;
uniform vec4 uClicks[4];
uniform int uClickEffect;
uniform float uIntro;
uniform float uFrame;
in vec2 vUv;
layout(location = 0) out vec4 outColor;
layout(location = 1) out vec4 outAux;
${COMMON}
vec2 hash22(vec2 p) {
  vec3 q = fract(vec3(p.xyx) * vec3(0.1031, 0.103, 0.0973));
  q += dot(q, q.yzx + 33.33);
  return fract((q.xx + q.yz) * q.zy) * 2.0 - 1.0;
}

float noise(vec2 p) {
  vec2 i = floor(p);
  vec2 f = fract(p);
  vec2 u = f * f * f * (f * (f * 6.0 - 15.0) + 10.0);
  float a = dot(hash22(i), f);
  float b = dot(hash22(i + vec2(1.0, 0.0)), f - vec2(1.0, 0.0));
  float c = dot(hash22(i + vec2(0.0, 1.0)), f - vec2(0.0, 1.0));
  float d = dot(hash22(i + vec2(1.0, 1.0)), f - vec2(1.0, 1.0));
  return 0.5 + 0.5 * mix(mix(a, b, u.x), mix(c, d, u.x), u.y);
}

vec3 labToRgb(vec3 lab) {
  float l = lab.x + 0.3963377774 * lab.y + 0.2158037573 * lab.z;
  float m = lab.x - 0.1055613458 * lab.y - 0.0638541728 * lab.z;
  float s = lab.x - 0.0894841775 * lab.y - 1.2914855480 * lab.z;
  l = l * l * l;
  m = m * m * m;
  s = s * s * s;
  return vec3(
    4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s
  );
}

vec3 encode(vec3 c) {
  c = clamp(c, 0.0, 1.0);
  return mix(c * 12.92, 1.055 * pow(c, vec3(1.0 / 2.4)) - 0.055, step(0.0031308, c));
}

vec3 horizon(vec2 p, float time, out float order) {
  float span = 0.5 * max(uAspect, 1.0);
  float x = p.x / span;
  float arch = -0.17 - 0.2 * x * x + 0.02 * sin(time * 0.6);
  float soft = mix(0.05, 0.22, uSoftness);
  float edge = p.y - arch;
  float rim = 0.38 * smoothstep(-soft, 0.42, edge);
  vec2 sun = vec2(0.08 * sin(time * 0.31) * span, 0.58);
  float spread = length((p - sun) / vec2(0.95 * span, 0.75));
  float sky = mix(0.55, 1.0, smoothstep(0.2, 0.95, spread));
  order = clamp(edge * 1.3, 0.0, 1.0);
  return vec3(rim, sky, smoothstep(0.18, 0.62, edge));
}

vec3 pinch(vec2 p, float time, out float order) {
  float span = 0.5 * max(uAspect, 0.75);
  float x = p.x / span;
  float sway = 0.02 * sin(x * 1.7 + time * 0.55);
  float breathe = 1.0 + 0.06 * sin(time * 0.8);
  float width = (0.13 + 0.22 * x * x) * breathe * mix(0.85, 1.2, uSoftness);
  float y = abs(p.y - sway) / width;
  float t = exp(-pow(y, 2.2)) * (0.42 + 0.58 * exp(-x * x * 1.8));
  order = clamp(abs(p.y - sway) * 2.4 + abs(x) * 0.3, 0.0, 1.0);
  return vec3(t, t, 0.0);
}

vec3 rise(vec2 p, float time, out float order) {
  float wide = max(uAspect, 0.9);
  vec2 center = vec2(0.05 * sin(time * 0.45) * wide, -0.7);
  vec2 radius = vec2(0.82 * wide, 0.64 * (1.0 + 0.04 * sin(time * 0.8)));
  float d = length((p - center) / radius);
  float soft = mix(0.6, 1.15, uSoftness);
  float t = clamp(pow(clamp(1.0 - d, 0.0, 1.0), soft) * 1.35, 0.0, 1.0);
  order = clamp((d - 0.2) * 1.3, 0.0, 1.0);
  return vec3(t, t, 0.0);
}

vec3 eclipse(vec2 p, float time, out float order) {
  float fit = min(1.0, uAspect * 1.25);
  float r = 0.23 * fit * (1.0 + 0.015 * sin(time * 0.9));
  float angle = atan(p.y, p.x);
  float rays = noise(vec2(cos(angle), sin(angle)) * 2.2 + time * 0.08) * 0.8 + 0.6;
  float d = length(p) - r;
  float reach = mix(0.07, 0.15, uSoftness) * rays * fit;
  float t = smoothstep(-0.006, 0.006 + 0.02 * uSoftness, d) * exp(-max(d, 0.0) / reach);
  order = clamp(d * 2.0, 0.0, 1.0);
  return vec3(t, t, 0.0);
}

vec4 tone(float t) {
  float x = smoothstep(0.3, 1.0, t) * float(uCount - 1);
  int index = int(floor(x));
  return vec4(mix(uRamp[index], uRamp[min(index + 1, uCount - 1)], fract(x)), smoothstep(0.0, 0.38, t));
}

void main() {
  vec2 p = (vUv - 0.5) * vec2(uAspect, 1.0);
  float time = uTime;
  vec2 q = p / uScale;
  vec2 warp = vec2(
    noise(q * 1.6 + uSeed + vec2(0.0, time * 0.3)),
    noise(q * 1.6 + uSeed.yx + vec2(4.3, -time * 0.24))
  ) - 0.5;
  q += warp * uFlow * (uShape == 3 ? 0.04 : 0.18);
  float order = 0.0;
  vec3 shape;
  if (uShape == 0) shape = horizon(q, time, order);
  else if (uShape == 1) shape = pinch(q, time, order);
  else if (uShape == 2) shape = rise(q, time, order);
  else shape = eclipse(q, time, order);

  float reveal = clamp((uIntro * 1.45 - order) / 0.45, 0.0, 1.0);
  reveal = reveal * reveal * (3.0 - 2.0 * reveal);

  float scramble = 0.0;
  for (int i = 0; i < 24; i++) {
    vec4 point = uTrail[i];
    if (point.z <= 0.0) continue;
    vec2 d = p - point.xy;
    scramble = max(scramble, point.z * exp(-dot(d, d) / (uRadius * uRadius)));
  }
  for (int i = 0; i < 4; i++) {
    vec4 c = uClicks[i];
    if (c.w <= 0.0) continue;
    float d = length(p - c.xy);
    if (uClickEffect == 1) {
      scramble = max(scramble, exp(-pow((d - c.z * 0.75) / 0.06, 2.0)) * c.w);
    } else if (uClickEffect == 2) {
      float size = 0.08 + 0.22 * (1.0 - exp(-c.z * 5.0));
      scramble = max(scramble, (1.0 - smoothstep(size * 0.6, size, d)) * c.w);
    }
  }
  vec2 t = clamp(shape.xy * mix(0.7, 1.0, reveal), 0.0, 1.0);
  vec4 mixed = mix(tone(t.x), tone(t.y), shape.z);
  vec3 color = encode(labToRgb(mixed.rgb));
  float alpha = mixed.a * reveal;
  float dither = (hash12(gl_FragCoord.xy + uFrame * 13.7) - 0.5) / 255.0;
  outColor = clamp(vec4(color * alpha + dither, alpha + dither), 0.0, 1.0);
  outAux = vec4(reveal, scramble, 0.0, 1.0);
}`

const GLYPHS = `
uniform sampler2D uField;
uniform sampler2D uAux;
uniform sampler2D uAtlas;
uniform vec2 uResolution;
uniform vec2 uCell;
uniform vec2 uOffset;
uniform vec2 uAtlasGrid;
uniform float uCount;
uniform float uDensity;
uniform float uOpacity;
uniform float uFlicker;
uniform float uDepth;
uniform float uGlyphTime;
uniform float uSeedValue;
uniform float uLight;
${COMMON}
float sampleGlyph(float index, vec2 local, vec2 coord, float soft) {
  float column = mod(index, uAtlasGrid.x);
  float row = floor(index / uAtlasGrid.x);
  vec2 atlasUv = vec2((column + local.x) / uAtlasGrid.x, (row + 1.0 - local.y) / uAtlasGrid.y);
  vec2 continuous = coord / uAtlasGrid;
  float scale = exp2(soft);
  return textureGrad(uAtlas, atlasUv, dFdx(continuous) * scale, dFdy(continuous) * scale).a;
}

vec4 glyphAt(vec2 px) {
  vec2 coord = (px - uOffset) / uCell;
  vec2 cell = floor(coord);
  vec2 local = coord - cell;
  vec2 uv = clamp(((cell + 0.5) * uCell + uOffset) / uResolution, vec2(0.0), vec2(1.0));
  vec4 field = texture(uField, uv);
  vec4 aux = texture(uAux, uv);
  vec3 visible = uLight > 0.5 ? field.rgb + (1.0 - field.a) : field.rgb;
  float luma = dot(visible, vec3(0.2126, 0.7152, 0.0722));
  float value = uLight > 0.5 ? clamp((1.0 - luma) * 1.5, 0.0, 1.0) : luma;
  float pick = hash12(cell + uSeedValue * 7.31);
  float level = hash12(cell * 1.73 + 4.1 + uSeedValue);
  float tick = floor(uGlyphTime * 9.0 + level * 9.0);
  float wobble = (hash12(cell * 2.31 + tick * 17.7) - 0.5) * uFlicker * 0.4 + (level - 0.5) * 0.1;
  float tone = clamp(pow(value, 0.75) + wobble, 0.0, 1.0);
  float index = floor(tone * (uCount - 1.0) + 0.5);
  float decode = max(aux.g, 1.0 - aux.r);
  if (decode > 0.02) {
    float frame = floor(uGlyphTime * 20.0);
    if (hash12(cell * 3.7 + frame * 5.3) < decode * 1.25) index = 1.0 + floor(hash12(cell + frame * 1.37) * (uCount - 1.0));
  }
  float present = step(pick, uDensity * mix(1.0, 0.3 + tone * 1.1, 0.55));
  float cutoff = smoothstep(0.03, 0.1, value);
  float focus = step(hash12(cell * 0.71 + 9.2 + uSeedValue), uDepth);
  float coverage = sampleGlyph(index, local, coord, focus * 1.2);
  float alpha = uOpacity * present * cutoff * coverage * mix(1.0, 0.35 + 0.65 * level, 0.55) * (1.0 - focus * 0.5);
  if (uLight < 0.5) {
    vec3 light = field.rgb * 0.55 + vec3(0.03) * field.a;
    return vec4(light * alpha, 0.6 * field.a * alpha);
  }
  vec3 ink = visible * 0.8;
  return vec4(ink * alpha, alpha);
}
`

const HALO = `#version 300 es
precision highp float;
uniform float uDownscale;
in vec2 vUv;
out vec4 outColor;
${GLYPHS}
void main() {
  outColor = glyphAt(gl_FragCoord.xy * uDownscale);
}`

const BLUR = `#version 300 es
precision highp float;
uniform sampler2D uSource;
uniform vec2 uStep;
in vec2 vUv;
out vec4 outColor;
void main() {
  vec4 sum = texture(uSource, vUv) * 0.2270270270;
  sum += texture(uSource, vUv + uStep * 1.3846153846) * 0.3162162162;
  sum += texture(uSource, vUv - uStep * 1.3846153846) * 0.3162162162;
  sum += texture(uSource, vUv + uStep * 3.2307692308) * 0.0702702703;
  sum += texture(uSource, vUv - uStep * 3.2307692308) * 0.0702702703;
  outColor = sum;
}`

const COMPOSITE = `#version 300 es
precision highp float;
uniform sampler2D uHalo;
uniform float uGlow;
uniform float uGradient;
uniform float uGrain;
uniform float uFrame;
in vec2 vUv;
out vec4 outColor;
${GLYPHS}
void main() {
  vec4 base = texture(uField, vUv) * uGradient;
  vec4 glyph = glyphAt(gl_FragCoord.xy);
  vec4 halo = texture(uHalo, vUv) * uGlow;
  vec4 color;
  if (uLight < 0.5) {
    color = base + glyph + halo;
  } else {
    color = glyph + base * (1.0 - glyph.a);
    color += halo * 0.6 * (1.0 - color.a);
  }
  float grain = (hash12(gl_FragCoord.xy + uFrame * vec2(17.0, 59.0)) + hash12(gl_FragCoord.xy * 1.31 + uFrame * 7.0) - 1.0) * uGrain;
  float body = clamp(color.a, 0.0, 1.0);
  color.rgb += grain * (0.25 + body) * 0.5;
  color.a = clamp(color.a, 0.0, 1.0);
  color.rgb = clamp(color.rgb, 0.0, color.a);
  outColor = color;
}`

// clamp bounds a numeric parameter to its valid shader range.
const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value))

// toLinear converts one sRGB channel to linear light prior to OKLab conversion.
const toLinear = (value: number) =>
  value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4

// toLab converts normalized sRGB triples to OKLab for perceptually uniform gradient blending.
const toLab = ([r, g, b]: number[]): number[] => {
  const lr = toLinear(r)
  const lg = toLinear(g)
  const lb = toLinear(b)
  const l = Math.cbrt(0.4122214708 * lr + 0.5363325363 * lg + 0.0514459929 * lb)
  const m = Math.cbrt(0.2119034982 * lr + 0.6806995451 * lg + 0.1073969566 * lb)
  const s = Math.cbrt(0.0883024619 * lr + 0.2817188376 * lg + 0.6299787005 * lb)
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ]
}

// labToRgb converts a perceptual palette sample back to linear RGB channels.
const labToRgb = ([l, a, b]: number[]) => {
  const light = l + 0.3963377774 * a + 0.2158037573 * b
  const middle = l - 0.1055613458 * a - 0.0638541728 * b
  const dark = l - 0.0894841775 * a - 1.291485548 * b
  const lightCube = light ** 3
  const middleCube = middle ** 3
  const darkCube = dark ** 3
  return [
    4.0767416621 * lightCube - 3.3077115913 * middleCube + 0.2309699292 * darkCube,
    -1.2684380046 * lightCube + 2.6097574011 * middleCube - 0.3413193965 * darkCube,
    -0.0041960863 * lightCube - 0.7034186147 * middleCube + 1.707614701 * darkCube,
  ]
}

// hash12 supplies the stable per-cell randomness used by shader density and glyph selection.
const hash12 = (x: number, y: number) => {
  let first = (((x * 0.1031) % 1) + 1) % 1
  let second = (((y * 0.1031) % 1) + 1) % 1
  let third = first
  const dot = first * (second + 33.33) + second * (third + 33.33) + third * (first + 33.33)
  first += dot
  second += dot
  third += dot
  const sample = (first + second) * third
  return sample - Math.floor(sample)
}

// hash22 creates the deterministic signed noise gradients used by the GPU field shader.
const hash22 = (x: number, y: number): [number, number] => {
  let first = (((x * 0.1031) % 1) + 1) % 1
  let second = (((y * 0.103) % 1) + 1) % 1
  let third = (((x * 0.0973) % 1) + 1) % 1
  const dot = first * (second + 33.33) + second * (third + 33.33) + third * (first + 33.33)
  first += dot
  second += dot
  third += dot
  const firstSample = (first + second) * third
  const secondSample = (first + third) * second
  return [
    (firstSample - Math.floor(firstSample)) * 2 - 1,
    (secondSample - Math.floor(secondSample)) * 2 - 1,
  ]
}

// noise samples the same smoothed gradient grid as the GPU field shader.
const noise = (x: number, y: number) => {
  const cellX = Math.floor(x)
  const cellY = Math.floor(y)
  const fractionX = x - cellX
  const fractionY = y - cellY
  const smoothX = fractionX ** 3 * (fractionX * (fractionX * 6 - 15) + 10)
  const smoothY = fractionY ** 3 * (fractionY * (fractionY * 6 - 15) + 10)
  const topLeft = hash22(cellX, cellY)
  const topRight = hash22(cellX + 1, cellY)
  const bottomLeft = hash22(cellX, cellY + 1)
  const bottomRight = hash22(cellX + 1, cellY + 1)
  const top =
    topLeft[0] * fractionX +
    topLeft[1] * fractionY +
    (topRight[0] * (fractionX - 1) +
      topRight[1] * fractionY -
      (topLeft[0] * fractionX + topLeft[1] * fractionY)) *
      smoothX
  const bottom =
    bottomLeft[0] * fractionX +
    bottomLeft[1] * (fractionY - 1) +
    (bottomRight[0] * (fractionX - 1) +
      bottomRight[1] * (fractionY - 1) -
      (bottomLeft[0] * fractionX + bottomLeft[1] * (fractionY - 1))) *
      smoothX
  return 0.5 + 0.5 * (top + (bottom - top) * smoothY)
}

// sampleGradientColor reproduces the GPU's blended OKLab ramp and sRGB output encoding.
const sampleGradientColor = (
  firstTone: number,
  secondTone: number,
  blend: number,
  ramp: number[][],
): [number, number, number] => {
  const sampleRamp = (value: number) => {
    const position = smoothstep(0.3, 1, value) * (ramp.length - 1)
    const index = Math.floor(position)
    const fraction = position - index
    const first = ramp[index] ?? ramp[0] ?? [0, 0, 0]
    const second = ramp[Math.min(index + 1, ramp.length - 1)] ?? first
    return first.map((channel, index) => channel + (second[index] - channel) * fraction)
  }
  const first = sampleRamp(firstTone)
  const second = sampleRamp(secondTone)
  const linear = labToRgb(
    first.map((channel, index) => channel + (second[index] - channel) * blend),
  )
  return linear.map((channel) => {
    const bounded = clamp(channel, 0, 1)
    const encoded = bounded <= 0.0031308 ? bounded * 12.92 : 1.055 * bounded ** (1 / 2.4) - 0.055
    return Math.round(encoded * 255)
  }) as [number, number, number]
}

const compile = (gl: WebGL2RenderingContext, type: number, source: string) => {
  const shader = gl.createShader(type)
  if (!shader) return null
  gl.shaderSource(shader, source)
  gl.compileShader(shader)
  return shader
}

const link = (gl: WebGL2RenderingContext, fragmentSource: string): Program | null => {
  const vertex = compile(gl, gl.VERTEX_SHADER, VERTEX)
  const fragment = compile(gl, gl.FRAGMENT_SHADER, fragmentSource)
  const program = gl.createProgram()
  if (!vertex || !fragment || !program) return null
  gl.attachShader(program, vertex)
  gl.attachShader(program, fragment)
  gl.linkProgram(program)
  gl.deleteShader(vertex)
  gl.deleteShader(fragment)
  return { program, uniforms: {} }
}

const resolve = (gl: WebGL2RenderingContext, item: Program) => {
  if (!gl.getProgramParameter(item.program, gl.LINK_STATUS)) return false
  const count = gl.getProgramParameter(item.program, gl.ACTIVE_UNIFORMS)
  for (let i = 0; i < count; i++) {
    const info = gl.getActiveUniform(item.program, i)
    if (!info) continue
    const name = info.name.replace(/\[0\]$/, '')
    item.uniforms[name] = gl.getUniformLocation(item.program, name)
  }
  return true
}

const createTarget = (gl: WebGL2RenderingContext, count: number): Target => {
  const textures = Array.from({ length: count }, () => {
    const texture = gl.createTexture()
    gl.bindTexture(gl.TEXTURE_2D, texture)
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
    return texture
  })
  return { textures, framebuffer: gl.createFramebuffer(), width: 0, height: 0 }
}

const sizeTarget = (gl: WebGL2RenderingContext, target: Target, width: number, height: number) => {
  if (target.width === width && target.height === height) return
  target.width = width
  target.height = height
  gl.bindFramebuffer(gl.FRAMEBUFFER, target.framebuffer)
  target.textures.forEach((texture, i) => {
    gl.bindTexture(gl.TEXTURE_2D, texture)
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, width, height, 0, gl.RGBA, gl.UNSIGNED_BYTE, null)
    gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0 + i, gl.TEXTURE_2D, texture, 0)
  })
  gl.bindFramebuffer(gl.FRAMEBUFFER, null)
}

// buildAtlas rasterizes the ordered glyph ramp onto an offscreen canvas and uploads it
// as a mipmapped WebGL2 alpha texture.
const buildAtlas = (gl: WebGL2RenderingContext, characters: string, fontFamily: string): Atlas => {
  const list = [...new Set([...characters].filter((char) => char !== '\n' && char !== '\r'))]
  if (!list.length) list.push(' ')
  const font = `300 ${Math.round(ATLAS_CELL_H * FONT_SCALE)}px ${fontFamily}`
  const columns = Math.min(ATLAS_COLUMNS, list.length)
  const rows = Math.ceil(list.length / columns)
  const canvas = document.createElement('canvas')
  canvas.width = ATLAS_CELL_W * columns
  canvas.height = ATLAS_CELL_H * rows
  const context = canvas.getContext('2d')
  if (context) {
    context.font = font
    context.textAlign = 'center'
    context.textBaseline = 'middle'
    context.fillStyle = '#fff'
    list.forEach((char, index) => {
      const column = index % columns
      const row = Math.floor(index / columns)
      context.fillText(
        char,
        column * ATLAS_CELL_W + ATLAS_CELL_W / 2,
        row * ATLAS_CELL_H + ATLAS_CELL_H / 2 + 3,
      )
    })
  }
  const texture = gl.createTexture()
  gl.bindTexture(gl.TEXTURE_2D, texture)
  gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false)
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, gl.RGBA, gl.UNSIGNED_BYTE, canvas)
  gl.generateMipmap(gl.TEXTURE_2D)
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR)
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR)
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
  return { texture, count: list.length, grid: [columns, rows] }
}

const props = withDefaults(defineProps<GradientASCIIProps>(), {
  colors: () => ['#1e3fd8', '#f6f8ff', '#a5d8ff', '#38bdf8'],
  shape: 'horizon',
  characters: ' =+xX0S8#@',
  cellSize: 18,
  density: 0.8,
  glyphOpacity: 0.85,
  glow: 0.2,
  depthOfField: 0,
  flicker: 0.2,
  softness: 0.5,
  scale: 1,
  flow: 0.5,
  speed: 1,
  gradientOpacity: 0.9,
  grain: 0.08,
  variation: 0,
  mouseInteraction: true,
  scrambleRadius: 0.1,
  clickEffect: 'wave',
  intro: true,
  lightMode: false,
  ignoreReducedMotion: false,
  fontFamily: '',
  dpr: undefined,
  maxFps: 60,
  className: '',
  style: undefined,
})

const containerRef = ref<HTMLDivElement | null>(null)
const canvasRef = ref<HTMLCanvasElement | null>(null)
// fallbackCanvasRef owns the independent 2D surface; usesFallback selects which canvas is visible.
// Both renderer teardowns remain separate so a failed WebGL startup cannot leave
// observers, event listeners, or frame handles attached to the fallback path.
const fallbackCanvasRef = ref<HTMLCanvasElement | null>(null)
const usesFallback = ref(false)
let wakeHandler: (() => void) | null = null
let teardown: (() => void) | null = null
let teardownFallback: (() => void) | null = null

const settings = computed<Settings>(() => {
  const palette = (
    Array.isArray(props.colors) && props.colors.length ? props.colors : DEFAULT_COLORS
  ).slice(0, MAX_COLORS)
  return {
    colors: palette.length > 1 ? palette : [palette[0], palette[0]],
    shape: SHAPES[props.shape] ?? 0,
    characters: props.characters || DEFAULT_CHARACTERS,
    cellSize: clamp(props.cellSize, 6, 64),
    density: clamp(props.density, 0, 1),
    glyphOpacity: clamp(props.glyphOpacity, 0, 1),
    glow: clamp(props.glow, 0, 2),
    depthOfField: clamp(props.depthOfField, 0, 1),
    flicker: clamp(props.flicker, 0, 1),
    softness: clamp(props.softness, 0, 1),
    scale: clamp(props.scale, 0.4, 2.5),
    flow: clamp(props.flow, 0, 2),
    speed: Math.max(0, props.speed),
    gradientOpacity: clamp(props.gradientOpacity, 0, 1),
    grain: clamp(props.grain, 0, 0.4),
    variation: Math.max(0, props.variation),
    mouseInteraction: props.mouseInteraction,
    scrambleRadius: clamp(props.scrambleRadius, 0.02, 0.4),
    clickEffect: CLICK_EFFECTS[props.clickEffect] ?? 1,
    intro: props.intro,
    lightMode: props.lightMode,
    // Canvas needs a resolved family rather than CSS inheritance; copy the
    // container's typography and retain a generic fallback when styles are absent.
    fontFamily:
      props.fontFamily ||
      getComputedStyle(containerRef.value ?? document.documentElement).fontFamily ||
      'monospace',
    dpr: props.dpr,
    maxFps: clamp(props.maxFps, 10, 120),
  }
})

// smoothstep interpolates between edges with a cubic curve.
const smoothstep = (edge0: number, edge1: number, value: number): number => {
  const amount = clamp((value - edge0) / (edge1 - edge0), 0, 1)
  return amount * amount * (3 - 2 * amount)
}

// sampleFallbackField reproduces the original field shader's palette tones and intro mask.
// It receives centered shader coordinates and returns the two blended gradient
// samples separately because the horizon mixes them while the other shapes retain
// the original single-tone field. Each shape's edge drives the moving intro reveal;
// dim regions stay transparent instead of turning the space backdrop into lettering.
const sampleFallbackField = (
  x: number,
  y: number,
  aspect: number,
  time: number,
  s: Settings,
): FallbackField => {
  const px = x / s.scale
  const py = y / s.scale
  const seedX = s.variation * 3.17
  const seedY = s.variation * 1.91
  const warpX = noise(px * 1.6 + seedX, py * 1.6 + seedY + time * 0.3) - 0.5
  const warpY = noise(px * 1.6 + seedY + 4.3, py * 1.6 + seedX - time * 0.24) - 0.5
  const flow = s.flow * (s.shape === SHAPES.eclipse ? 0.04 : 0.18)
  const qx = px + warpX * flow
  const qy = py + warpY * flow

  if (s.shape === SHAPES.horizon) {
    const span = 0.5 * Math.max(aspect, 1)
    const horizontal = qx / span
    const edge = qy - (-0.17 - 0.2 * horizontal * horizontal + 0.02 * Math.sin(time * 0.6))
    const softness = 0.05 + 0.17 * s.softness
    const rim = 0.38 * smoothstep(-softness, 0.42, edge)
    const sunX = 0.08 * Math.sin(time * 0.31) * span
    const spread = Math.hypot((qx - sunX) / (0.95 * span), (qy - 0.58) / 0.75)
    const sky = 0.55 + 0.45 * smoothstep(0.2, 0.95, spread)
    return {
      first: rim,
      second: sky,
      blend: smoothstep(0.18, 0.62, edge),
      order: clamp(edge * 1.3, 0, 1),
    }
  }

  if (s.shape === SHAPES.pinch) {
    const span = 0.5 * Math.max(aspect, 0.75)
    const horizontal = qx / span
    const sway = 0.02 * Math.sin(horizontal * 1.7 + time * 0.55)
    const breathe = 1 + 0.06 * Math.sin(time * 0.8)
    const width = (0.13 + 0.22 * horizontal * horizontal) * breathe * (0.85 + 0.35 * s.softness)
    const distance = Math.abs(qy - sway)
    const intensity =
      Math.exp(-((distance / width) ** 2.2)) *
      (0.42 + 0.58 * Math.exp(-horizontal * horizontal * 1.8))
    return {
      first: intensity,
      second: intensity,
      blend: 0,
      order: clamp(distance * 2.4 + Math.abs(horizontal) * 0.3, 0, 1),
    }
  }

  if (s.shape === SHAPES.rise) {
    const wide = Math.max(aspect, 0.9)
    const centerX = 0.05 * Math.sin(time * 0.45) * wide
    const centerY = -0.7
    const radiusX = 0.82 * wide
    const radiusY = 0.64 * (1 + 0.04 * Math.sin(time * 0.8))
    const distance = Math.hypot((qx - centerX) / radiusX, (qy - centerY) / radiusY)
    const softness = 0.6 + 0.55 * s.softness
    const intensity = clamp(clamp(1 - distance, 0, 1) ** softness * 1.35, 0, 1)
    return {
      first: intensity,
      second: intensity,
      blend: 0,
      order: clamp((distance - 0.2) * 1.3, 0, 1),
    }
  }

  const fit = Math.min(1, aspect * 1.25)
  const radius = 0.23 * fit * (1 + 0.015 * Math.sin(time * 0.9))
  const distanceFromCenter = Math.hypot(qx, qy)
  const angle = Math.atan2(qy, qx)
  const rays =
    noise(Math.cos(angle) * 2.2 + time * 0.08, Math.sin(angle) * 2.2 + time * 0.08) * 0.8 + 0.6
  const distance = distanceFromCenter - radius
  const reach = (0.07 + 0.08 * s.softness) * rays * fit
  const intensity =
    smoothstep(-0.006, 0.006 + 0.02 * s.softness, distance) *
    Math.exp(-Math.max(distance, 0) / reach)
  return {
    first: intensity,
    second: intensity,
    blend: 0,
    order: clamp(distance * 2, 0, 1),
  }
}

// startFallback renders the existing light field with Canvas2D when WebGL cannot produce a usable frame.
// It uses the same normalized settings, font, shape, palette, visibility state,
// reduced-motion preference, and frame-rate limit as the WebGL renderer. Its
// separate canvas and cleanup preserve rendering after WebGL claims its own
// drawing context. Settings changes wake the active path, and teardown releases
// only this renderer's observer, listeners, and scheduled frame.
const startFallback = () => {
  if (usesFallback.value) return
  const container = containerRef.value
  const canvas = fallbackCanvasRef.value
  const context = canvas?.getContext('2d')
  if (!container || !canvas || !context) {
    console.warn('[GradientASCII.vue] Canvas2D fallback is unavailable')
    return
  }

  usesFallback.value = true
  let width = 1
  let height = 1
  let ratio = 1
  let time = 0
  let glyphTime = 0
  let raf = 0
  let last = 0
  let visible = true
  let disposed = false
  let mediaReduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false
  const pointer = { x: 0, y: 0, inside: false }
  const clicks: Point[] = []
  const trail: Point[] = []
  const isReduced = () => mediaReduced && !props.ignoreReducedMotion
  let introClock = settings.value.intro && !isReduced() ? 0 : 1
  // colorProbe parses palette entries once per palette; colorRamp retains OKLab channels for interpolation.
  const colorProbe = document.createElement('canvas').getContext('2d', { willReadFrequently: true })
  const fieldCanvas = document.createElement('canvas')
  const fieldContext = fieldCanvas.getContext('2d')
  const glyphCanvas = document.createElement('canvas')
  const glyphContext = glyphCanvas.getContext('2d')
  const stampCanvas = document.createElement('canvas')
  stampCanvas.width = ATLAS_CELL_W
  stampCanvas.height = ATLAS_CELL_H
  const stampContext = stampCanvas.getContext('2d')
  let paletteKey = ''
  let colorRamp: number[][] = []
  let fontKey = ''
  let fontRefresh = false

  // syncFont refreshes rasterized glyphs when the selected family or character set changes.
  // Font completion wakes only this live renderer, while a rejected request keeps the
  // browser's available glyphs and reports the unavailable family for diagnosis.
  const syncFont = () => {
    const s = settings.value
    const key = `${s.fontFamily}|${s.characters}`
    if (key === fontKey && !fontRefresh) return
    const changed = key !== fontKey
    fontKey = key
    fontRefresh = false
    const glyphs = [...new Set([...s.characters].filter((char) => char !== '\n' && char !== '\r'))]
    if (!glyphs.length) glyphs.push(' ')
    const columns = Math.min(ATLAS_COLUMNS, glyphs.length)
    glyphCanvas.width = columns * ATLAS_CELL_W
    glyphCanvas.height = Math.ceil(glyphs.length / columns) * ATLAS_CELL_H
    if (glyphContext) {
      glyphContext.font = `300 ${Math.round(ATLAS_CELL_H * FONT_SCALE)}px ${s.fontFamily}`
      glyphContext.textAlign = 'center'
      glyphContext.textBaseline = 'middle'
      glyphContext.fillStyle = '#fff'
      glyphs.forEach((glyph, index) => {
        glyphContext.fillText(
          glyph,
          (index % columns) * ATLAS_CELL_W + ATLAS_CELL_W / 2,
          Math.floor(index / columns) * ATLAS_CELL_H + ATLAS_CELL_H / 2 + 3,
        )
      })
    }
    if (!changed) return
    document.fonts?.load?.(`300 64px ${s.fontFamily}`, s.characters).then(
      () => {
        if (disposed || key !== fontKey) return
        fontRefresh = true
        wake()
      },
      (error) => {
        if (disposed || key !== fontKey) return
        console.warn(
          '[GradientASCII.vue] Font loading failed; keeping the available fallback glyphs',
          error,
        )
      },
    )
  }

  // draw follows the source component's field, tone, density, and glyph rules.
  // The source atlas centers one glyph within each 60-by-100 atlas cell, while
  // each rendered character cell scales by cellSize and preserves that ratio.
  // Separate field tones preserve the horizon's rim and sky, and the original
  // transparency mask keeps dark areas and unfinished intro regions unobtrusive.
  const draw = () => {
    if (!fieldContext || !glyphContext || !stampContext) return
    const s = settings.value
    syncFont()
    const cellHeight = s.cellSize
    const cellWidth = cellHeight * (ATLAS_CELL_W / ATLAS_CELL_H)
    const columns = Math.ceil(width / cellWidth)
    const rows = Math.ceil(height / cellHeight)
    const offsetX = (width - columns * cellWidth) / 2
    const offsetY = (height - rows * cellHeight) / 2
    const aspect = width / height
    const characters = [
      ...new Set([...s.characters].filter((char) => char !== '\n' && char !== '\r')),
    ]
    const glyphs = characters.length ? characters : [' ']
    const motionEnabled = !isReduced()
    const nextPaletteKey = s.colors.join(',')

    if (colorProbe && nextPaletteKey !== paletteKey) {
      paletteKey = nextPaletteKey
      colorRamp = s.colors.map((color) => {
        colorProbe.clearRect(0, 0, 1, 1)
        colorProbe.fillStyle = '#000000'
        colorProbe.fillStyle = color
        colorProbe.fillRect(0, 0, 1, 1)
        const [red, green, blue] = colorProbe.getImageData(0, 0, 1, 1).data
        return toLab([red / 255, green / 255, blue / 255])
      })
    }

    fieldCanvas.width = columns
    fieldCanvas.height = rows
    const pixels = fieldContext.createImageData(columns, rows)
    const samples: { color: number[]; alpha: number; reveal: number }[] = []
    for (let row = 0; row < rows; row++) {
      for (let column = 0; column < columns; column++) {
        const x = ((offsetX + (column + 0.5) * cellWidth) / width - 0.5) * aspect
        const y = 0.5 - (offsetY + (row + 0.5) * cellHeight) / height
        const field = sampleFallbackField(x, y, aspect, time, s)
        const reveal = s.intro ? smoothstep(0, 1, (introClock * 1.45 - field.order) / 0.45) : 1
        const intensity = 0.7 + 0.3 * reveal
        const first = clamp(field.first * intensity, 0, 1)
        const second = clamp(field.second * intensity, 0, 1)
        const firstAlpha = smoothstep(0, 0.38, first)
        const secondAlpha = smoothstep(0, 0.38, second)
        const alpha = (firstAlpha + (secondAlpha - firstAlpha) * field.blend) * reveal
        const color = sampleGradientColor(first, second, field.blend, colorRamp)
        const index = row * columns + column
        samples.push({ color, alpha, reveal })
        pixels.data.set([...color, Math.round(alpha * s.gradientOpacity * 255)], index * 4)
      }
    }
    fieldContext.putImageData(pixels, 0, 0)
    context.globalAlpha = 1
    context.globalCompositeOperation = 'source-over'
    context.shadowBlur = 0
    context.clearRect(0, 0, width, height)
    context.drawImage(fieldCanvas, offsetX, offsetY, columns * cellWidth, rows * cellHeight)
    context.globalCompositeOperation = s.lightMode ? 'source-over' : 'lighter'

    for (let row = 0; row < rows; row++) {
      for (let column = 0; column < columns; column++) {
        const left = offsetX + column * cellWidth
        const top = offsetY + row * cellHeight
        const x = ((left + cellWidth / 2) / width - 0.5) * aspect
        const y = 0.5 - (top + cellHeight / 2) / height
        const sample = samples[row * columns + column]
        const visible = sample.color.map((channel) =>
          s.lightMode
            ? (channel / 255) * sample.alpha + 1 - sample.alpha
            : (channel / 255) * sample.alpha,
        )
        const luma = visible[0] * 0.2126 + visible[1] * 0.7152 + visible[2] * 0.0722
        const value = s.lightMode ? clamp((1 - luma) * 1.5, 0, 1) : luma
        const cutoff = smoothstep(0.03, 0.1, value)
        if (!cutoff) continue

        const cellX = column
        const cellY = rows - row - 1
        const random = hash12(cellX + s.variation * 7.31, cellY + s.variation * 7.31)
        const level = hash12(cellX * 1.73 + 4.1 + s.variation, cellY * 1.73 + 4.1 + s.variation)
        const glyphTick = Math.floor(glyphTime * 9 + level * 9)
        const wobble =
          (hash12(cellX * 2.31 + glyphTick * 17.7, cellY * 2.31 + glyphTick * 17.7) - 0.5) *
            (motionEnabled ? s.flicker : 0) *
            0.4 +
          (level - 0.5) * 0.1
        const tone = clamp(Math.pow(value, 0.75) + wobble, 0, 1)
        let scramble = 0
        for (const point of trail) {
          const distance = Math.hypot(x - point.x, y - point.y)
          const fade = (1 - point.age / TRAIL_LIFE) ** 2
          scramble = Math.max(scramble, fade * Math.exp(-((distance / s.scrambleRadius) ** 2)))
        }

        for (const click of clicks) {
          const distance = Math.hypot(x - click.x, y - click.y)
          const fade = Math.min(1, click.age / 0.08) * (1 - click.age / CLICK_LIFE) ** 2
          if (s.clickEffect === CLICK_EFFECTS.wave) {
            const ring = (distance - click.age * 0.75) / 0.06
            scramble = Math.max(scramble, Math.exp(-(ring * ring)) * fade)
          } else if (s.clickEffect === CLICK_EFFECTS.burst) {
            const size = 0.08 + 0.22 * (1 - Math.exp(-click.age * 5))
            scramble = Math.max(scramble, (1 - smoothstep(size * 0.6, size, distance)) * fade)
          }
        }

        const present = random <= s.density * (0.45 + (0.3 + tone * 1.1) * 0.55)
        if (!present) continue
        const focus =
          hash12(cellX * 0.71 + 9.2 + s.variation, cellY * 0.71 + 9.2 + s.variation) <=
          s.depthOfField
        const glyphAlpha =
          s.glyphOpacity * cutoff * (0.45 + 0.55 * (0.35 + 0.65 * level)) * (focus ? 0.5 : 1)
        let glyphIndex = Math.floor(tone * (glyphs.length - 1) + 0.5)
        const decode = Math.max(scramble, 1 - sample.reveal)
        const decodeFrame = Math.floor(glyphTime * 20)
        if (
          decode > 0.02 &&
          glyphs.length > 1 &&
          hash12(cellX * 3.7 + decodeFrame * 5.3, cellY * 3.7 + decodeFrame * 5.3) < decode * 1.25
        ) {
          glyphIndex =
            1 +
            Math.floor(
              hash12(cellX + decodeFrame * 1.37, cellY + decodeFrame * 1.37) * (glyphs.length - 1),
            )
        }

        const ink = s.lightMode
          ? visible.map((channel) => Math.round(channel * 0.8 * 255))
          : sample.color.map((channel) =>
              Math.round(clamp((channel / 255) * (0.55 / 0.6) + 0.05, 0, 1) * 255),
            )
        const atlasColumns = Math.min(ATLAS_COLUMNS, glyphs.length)
        stampContext.globalCompositeOperation = 'source-over'
        stampContext.clearRect(0, 0, ATLAS_CELL_W, ATLAS_CELL_H)
        stampContext.drawImage(
          glyphCanvas,
          (glyphIndex % atlasColumns) * ATLAS_CELL_W,
          Math.floor(glyphIndex / atlasColumns) * ATLAS_CELL_H,
          ATLAS_CELL_W,
          ATLAS_CELL_H,
          0,
          0,
          ATLAS_CELL_W,
          ATLAS_CELL_H,
        )
        stampContext.globalCompositeOperation = 'source-in'
        stampContext.fillStyle = `rgb(${ink.join(' ')})`
        stampContext.fillRect(0, 0, ATLAS_CELL_W, ATLAS_CELL_H)
        context.globalAlpha = glyphAlpha * (s.lightMode ? 1 : 0.6 * sample.alpha)
        context.shadowColor = `rgb(${ink.join(' ')})`
        context.shadowBlur = Math.min(cellHeight * (s.glow * 0.5 + (focus ? 0.1 : 0)), 24)
        context.drawImage(stampCanvas, left, top, cellWidth, cellHeight)
      }
    }

    context.globalAlpha = 1
    context.shadowBlur = 0
  }

  // frame advances the fallback clock, intro reveal, and click lifetimes for visible rendering.
  // Visibility changes cancel pending work and restart elapsed-time measurement
  // when rendering resumes, so hidden intervals do not advance the field. The
  // maxFps setting limits scheduled draws; reduced motion publishes one static
  // frame and clears transient effects instead of leaving a recurring loop.
  const frame = (now: number) => {
    raf = 0
    if (disposed || !visible || document.hidden) return
    const reduced = isReduced()
    const s = settings.value
    const minimumFrameMs = s.maxFps < 60 ? 1000 / s.maxFps : 0
    if (minimumFrameMs > 0 && last && now - last < minimumFrameMs - 1) {
      raf = requestAnimationFrame(frame)
      return
    }

    const delta = last ? clamp((now - last) / 1000, 0.001, 0.067) : 1 / 60
    last = now
    if (!reduced) {
      time += delta * s.speed * 0.5
      glyphTime += delta * Math.max(s.speed, 0.15)
    }
    if (introClock < 1) introClock = Math.min(1, introClock + delta / INTRO_SECONDS)
    clicks.forEach((click) => {
      click.age += delta
    })
    while (clicks.length && clicks[clicks.length - 1].age > CLICK_LIFE) clicks.pop()
    trail.forEach((point) => {
      point.age += delta
    })
    while (trail.length && trail[trail.length - 1].age > TRAIL_LIFE) trail.pop()
    draw()

    if (!reduced || introClock < 1 || clicks.length || trail.length) {
      raf = requestAnimationFrame(frame)
      return
    }
    last = 0
  }

  // wake schedules one frame when visibility, settings, or pointer input changes.
  // Duplicate notifications share the pending handle, and hidden documents remain
  // gated by frame so late observer callbacks cannot draw in a background tab.
  function wake() {
    if (!raf && !disposed && visible && !document.hidden) raf = requestAnimationFrame(frame)
  }

  // resize updates the backing store at the selected device scale before drawing.
  // The current field is published immediately so a newly visible or resized canvas
  // never waits for animation timing to show its first frame.
  const resize = () => {
    const s = settings.value
    width = Math.max(1, container.clientWidth)
    height = Math.max(1, container.clientHeight)
    ratio = Math.min(s.dpr || window.devicePixelRatio || 1, 2)
    canvas.width = Math.max(1, Math.round(width * ratio))
    canvas.height = Math.max(1, Math.round(height * ratio))
    context.setTransform(ratio, 0, 0, ratio, 0, 0)
    if (visible && !document.hidden) draw()
    wake()
  }

  // locate maps pointer events into the same centered coordinate system as the field.
  const locate = (event: PointerEvent) => {
    const rect = container.getBoundingClientRect()
    const x = (event.clientX - rect.left) / Math.max(1, rect.width)
    const y = 1 - (event.clientY - rect.top) / Math.max(1, rect.height)
    pointer.inside = x >= 0 && x <= 1 && y >= 0 && y <= 1
    pointer.x = (x - 0.5) * (rect.width / Math.max(1, rect.height))
    pointer.y = y - 0.5
  }

  // onPointerMove samples pointer position only while visible and wakes the renderer
  // when the cursor enters or leaves the field. The global listener does not schedule
  // redraws for unrelated movement elsewhere in the page.
  const onPointerMove = (event: PointerEvent) => {
    const wasInside = pointer.inside
    locate(event)
    if (!visible || (!pointer.inside && !wasInside)) return
    if (!settings.value.mouseInteraction || isReduced()) return
    const head = trail[0]
    if (
      pointer.inside &&
      (!head || Math.hypot(pointer.x - head.x, pointer.y - head.y) >= TRAIL_STEP)
    ) {
      trail.unshift({ x: pointer.x, y: pointer.y, age: 0 })
      trail.length = Math.min(trail.length, MAX_TRAIL)
    }
    wake()
  }

  // onPointerDown records a bounded ripple only for the active field when pointer
  // interaction is enabled. Reduced-motion and offscreen states reject effects before
  // they can schedule a frame or extend the click lifetime.
  const onPointerDown = (event: PointerEvent) => {
    locate(event)
    const s = settings.value
    if (!visible || !pointer.inside || !s.clickEffect || isReduced()) return
    clicks.unshift({ x: pointer.x, y: pointer.y, age: 0 })
    if (clicks.length > MAX_CLICKS) clicks.pop()
    wake()
  }

  const resizeObserver = new ResizeObserver(resize)
  resizeObserver.observe(container)
  const stopActivity = observeVisualActivity(container, (active) => {
    visible = active
    cancelAnimationFrame(raf)
    raf = 0
    last = 0
    if (active) wake()
  })
  const stopMotion = observeReducedMotion((reduced) => {
    mediaReduced = reduced
    if (isReduced()) {
      introClock = 1
      clicks.length = 0
      trail.length = 0
    }
    wake()
  })
  window.addEventListener('pointermove', onPointerMove, { passive: true })
  window.addEventListener('pointerdown', onPointerDown, { passive: true })
  wakeHandler = wake
  teardownFallback = () => {
    if (disposed) return
    disposed = true
    cancelAnimationFrame(raf)
    wakeHandler = null
    resizeObserver.disconnect()
    stopActivity()
    stopMotion()
    window.removeEventListener('pointermove', onPointerMove)
    window.removeEventListener('pointerdown', onPointerDown)
  }
  resize()
  wake()
}

// setup selects the WebGL renderer and owns its resources, observers, and input handlers.
// A missing context or synchronous shader failure selects Canvas2D before GPU
// observers are installed. When parallel shader compilation completes with an
// invalid program, setup disposes the WebGL renderer before starting the fallback;
// that ordering releases its listeners and GPU allocations before another path
// takes over. The separate canvas preserves the field because context types cannot
// change on the WebGL-owned surface, and the same settings drive either renderer.
const setup = () => {
  const container = containerRef.value
  const canvas = canvasRef.value
  const gl = canvas?.getContext('webgl2', {
    alpha: true,
    premultipliedAlpha: true,
    antialias: false,
    depth: false,
    stencil: false,
  })
  if (!container || !canvas || !gl) {
    startFallback()
    return
  }

  const parallel = gl.getExtension('KHR_parallel_shader_compile')
  const field = link(gl, FIELD)
  const halo = link(gl, HALO)
  const blur = link(gl, BLUR)
  const composite = link(gl, COMPOSITE)
  if (!field || !halo || !blur || !composite) {
    ;[field, halo, blur, composite].forEach((item) => {
      if (item) gl.deleteProgram(item.program)
    })
    startFallback()
    return
  }
  const programs = [field, halo, blur, composite]
  if (!parallel && !programs.every((item) => resolve(gl, item))) {
    programs.forEach((item) => gl.deleteProgram(item.program))
    startFallback()
    return
  }
  const vao = gl.createVertexArray()
  const fieldTarget = createTarget(gl, 2)
  const haloA = createTarget(gl, 1)
  const haloB = createTarget(gl, 1)

  const probe = document.createElement('canvas').getContext('2d', { willReadFrequently: true })
  const colorCache = new Map<string, number[]>()
  const parse = (value: string): number[] => {
    const key = String(value)
    const cached = colorCache.get(key)
    if (cached) return cached
    let rgb: number[] = [0, 0, 0]
    if (probe) {
      probe.clearRect(0, 0, 1, 1)
      probe.fillStyle = '#000000'
      probe.fillStyle = key
      probe.fillRect(0, 0, 1, 1)
      const [r, g, b] = probe.getImageData(0, 0, 1, 1).data
      rgb = [r / 255, g / 255, b / 255]
    }
    colorCache.set(key, rgb)
    return rgb
  }

  let mediaReduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false
  // isReduced applies the caller's explicit override to the live system preference.
  const isReduced = () => mediaReduced && !props.ignoreReducedMotion
  const view = { width: 1, height: 1, ratio: 1 }
  const ramp = new Float32Array(MAX_COLORS * 3)
  const clickData = new Float32Array(MAX_CLICKS * 4)
  const clicks: Point[] = []
  const trailData = new Float32Array(MAX_TRAIL * 4)
  const trail: Point[] = []
  const pointer = { x: 0, y: 0, inside: false }
  let atlas: Atlas | null = null
  let atlasKey = ''
  let atlasRefresh = false
  let paletteKey = ''
  let time = 0
  let glyphTime = 0
  let introClock = settings.value.intro && !isReduced() ? 0 : 1
  let frameSeed = 0
  let grainClock = 0
  let raf = 0
  let last = 0
  let visible = true
  let disposed = false
  let ready = !parallel

  const linked = () =>
    !parallel ||
    programs.every((item) => gl.getProgramParameter(item.program, parallel.COMPLETION_STATUS_KHR))

  const release = () => {
    if (gl.isContextLost()) return
    if (!ready && !linked()) {
      requestAnimationFrame(release)
      return
    }
    programs.forEach((item) => gl.deleteProgram(item.program))
  }

  // syncAtlas builds glyphs for the current font and character selection.
  // Font completion only marks a refresh; the next visible draw replaces its texture,
  // so hidden tabs do not upload an atlas asynchronously.
  const syncAtlas = () => {
    const s = settings.value
    const key = `${s.fontFamily}|${s.characters}`
    if (key === atlasKey && atlas) {
      if (atlasRefresh) {
        gl.deleteTexture(atlas.texture)
        atlas = buildAtlas(gl, s.characters, s.fontFamily)
        atlasRefresh = false
      }
      return
    }
    atlasKey = key
    atlasRefresh = false
    if (atlas) gl.deleteTexture(atlas.texture)
    atlas = buildAtlas(gl, s.characters, s.fontFamily)
    document.fonts?.load?.(`300 64px ${s.fontFamily}`, s.characters).then(
      () => {
        if (disposed || atlasKey !== key) return
        // Preserve the loaded font notification while hidden; wake only admits
        // a visible frame, and syncAtlas performs the upload inside that draw.
        atlasRefresh = true
        wake()
      },
      (error) => {
        // Glyphs already built from the available font remain usable when the
        // requested web font fails, so retain that atlas and report the cause.
        console.warn(
          '[GradientASCII.vue] Font loading failed; keeping the available glyph atlas',
          error,
        )
      },
    )
  }

  const syncPalette = () => {
    const s = settings.value
    const key = s.colors.join(',')
    if (key === paletteKey) return
    paletteKey = key
    s.colors.forEach((color, i) => ramp.set(toLab(parse(color)), i * 3))
  }

  const bindGlyphs = (program: Program, width: number, height: number) => {
    if (!atlas) return
    const s = settings.value
    const u = program.uniforms
    const cellH = s.cellSize * view.ratio
    const cellW = cellH * (ATLAS_CELL_W / ATLAS_CELL_H)
    gl.activeTexture(gl.TEXTURE0)
    gl.bindTexture(gl.TEXTURE_2D, fieldTarget.textures[0])
    gl.uniform1i(u.uField, 0)
    gl.activeTexture(gl.TEXTURE1)
    gl.bindTexture(gl.TEXTURE_2D, fieldTarget.textures[1])
    gl.uniform1i(u.uAux, 1)
    gl.activeTexture(gl.TEXTURE2)
    gl.bindTexture(gl.TEXTURE_2D, atlas.texture)
    gl.uniform1i(u.uAtlas, 2)
    gl.uniform2f(u.uResolution, width, height)
    gl.uniform2f(u.uCell, cellW, cellH)
    gl.uniform2f(
      u.uOffset,
      (width - Math.ceil(width / cellW) * cellW) / 2,
      (height - Math.ceil(height / cellH) * cellH) / 2,
    )
    gl.uniform2f(u.uAtlasGrid, atlas.grid[0], atlas.grid[1])
    gl.uniform1f(u.uCount, atlas.count)
    gl.uniform1f(u.uDensity, s.density)
    gl.uniform1f(u.uOpacity, s.glyphOpacity)
    gl.uniform1f(u.uFlicker, isReduced() ? 0 : s.flicker)
    gl.uniform1f(u.uDepth, s.depthOfField)
    gl.uniform1f(u.uGlyphTime, glyphTime)
    gl.uniform1f(u.uSeedValue, s.variation)
    gl.uniform1f(u.uLight, s.lightMode ? 1 : 0)
  }

  const draw = () => {
    if (!ready) return
    const s = settings.value
    const aspect = view.width / view.height
    syncAtlas()
    syncPalette()
    gl.bindVertexArray(vao)
    gl.disable(gl.BLEND)

    gl.bindFramebuffer(gl.FRAMEBUFFER, fieldTarget.framebuffer)
    gl.drawBuffers([gl.COLOR_ATTACHMENT0, gl.COLOR_ATTACHMENT1])
    gl.viewport(0, 0, fieldTarget.width, fieldTarget.height)
    gl.useProgram(field.program)
    const fu = field.uniforms
    gl.uniform1f(fu.uAspect, aspect)
    gl.uniform1f(fu.uTime, time)
    gl.uniform1i(fu.uShape, s.shape)
    gl.uniform3fv(fu.uRamp, ramp)
    gl.uniform1i(fu.uCount, s.colors.length)
    gl.uniform1f(fu.uScale, s.scale)
    gl.uniform1f(fu.uSoftness, s.softness)
    gl.uniform1f(fu.uFlow, s.flow)
    gl.uniform2f(fu.uSeed, s.variation * 3.17, s.variation * 1.91)
    gl.uniform4fv(fu.uTrail, trailData)
    gl.uniform1f(fu.uRadius, s.scrambleRadius)
    gl.uniform4fv(fu.uClicks, clickData)
    gl.uniform1i(fu.uClickEffect, s.clickEffect)
    gl.uniform1f(fu.uIntro, introClock)
    gl.uniform1f(fu.uFrame, frameSeed)
    gl.drawArrays(gl.TRIANGLES, 0, 3)

    const glowing = s.glow > 0.001
    if (glowing) {
      gl.bindFramebuffer(gl.FRAMEBUFFER, haloA.framebuffer)
      gl.drawBuffers([gl.COLOR_ATTACHMENT0])
      gl.viewport(0, 0, haloA.width, haloA.height)
      gl.useProgram(halo.program)
      bindGlyphs(halo, canvas.width, canvas.height)
      gl.uniform1f(halo.uniforms.uDownscale, canvas.width / haloA.width)
      gl.drawArrays(gl.TRIANGLES, 0, 3)

      gl.useProgram(blur.program)
      gl.activeTexture(gl.TEXTURE0)
      gl.uniform1i(blur.uniforms.uSource, 0)
      gl.bindFramebuffer(gl.FRAMEBUFFER, haloB.framebuffer)
      gl.bindTexture(gl.TEXTURE_2D, haloA.textures[0])
      gl.uniform2f(blur.uniforms.uStep, 1 / haloA.width, 0)
      gl.drawArrays(gl.TRIANGLES, 0, 3)
      gl.bindFramebuffer(gl.FRAMEBUFFER, haloA.framebuffer)
      gl.bindTexture(gl.TEXTURE_2D, haloB.textures[0])
      gl.uniform2f(blur.uniforms.uStep, 0, 1 / haloA.height)
      gl.drawArrays(gl.TRIANGLES, 0, 3)
    }

    gl.bindFramebuffer(gl.FRAMEBUFFER, null)
    gl.viewport(0, 0, canvas.width, canvas.height)
    gl.useProgram(composite.program)
    bindGlyphs(composite, canvas.width, canvas.height)
    const cu = composite.uniforms
    gl.activeTexture(gl.TEXTURE3)
    gl.bindTexture(gl.TEXTURE_2D, haloA.textures[0])
    gl.uniform1i(cu.uHalo, 3)
    gl.uniform1f(cu.uGlow, glowing ? s.glow : 0)
    gl.uniform1f(cu.uGradient, s.gradientOpacity)
    gl.uniform1f(cu.uGrain, s.grain)
    gl.uniform1f(cu.uFrame, frameSeed)
    gl.drawArrays(gl.TRIANGLES, 0, 3)
  }

  const resize = () => {
    const s = settings.value
    view.width = Math.max(1, container.clientWidth)
    view.height = Math.max(1, container.clientHeight)
    view.ratio = Math.min(s.dpr || window.devicePixelRatio || 1, 2)
    canvas.width = Math.max(1, Math.round(view.width * view.ratio))
    canvas.height = Math.max(1, Math.round(view.height * view.ratio))
    sizeTarget(
      gl,
      fieldTarget,
      Math.max(1, Math.round(canvas.width / 2)),
      Math.max(1, Math.round(canvas.height / 2)),
    )
    const haloWidth = Math.max(1, Math.round(canvas.width / 4))
    const haloHeight = Math.max(1, Math.round(canvas.height / 4))
    sizeTarget(gl, haloA, haloWidth, haloHeight)
    sizeTarget(gl, haloB, haloWidth, haloHeight)
    if (visible && !document.hidden) draw()
    wake()
  }

  const updateInput = (dt: number) => {
    trail.forEach((point) => {
      point.age += dt
    })
    while (trail.length && trail[trail.length - 1].age > TRAIL_LIFE) trail.pop()
    for (let i = 0; i < MAX_TRAIL; i++) {
      const point = trail[i]
      if (!point) {
        trailData[i * 4 + 2] = 0
        continue
      }
      const k = 1 - point.age / TRAIL_LIFE
      trailData.set([point.x, point.y, k * k, 0], i * 4)
    }
    clicks.forEach((click) => {
      click.age += dt
    })
    while (clicks.length && clicks[clicks.length - 1].age > CLICK_LIFE) clicks.pop()
    for (let i = 0; i < MAX_CLICKS; i++) {
      const click = clicks[i]
      if (!click) {
        clickData[i * 4 + 3] = 0
        continue
      }
      const k = click.age / CLICK_LIFE
      const envelope = Math.min(1, click.age / 0.08) * (1 - k) * (1 - k)
      clickData.set([click.x, click.y, click.age, envelope], i * 4)
    }
  }

  // frame advances visible shader state and schedules another frame while motion
  // remains active. Hidden frames return before glyph generation, GPU work, or elapsed-time
  // integration can change the retained field.
  const frame = (now: number) => {
    raf = 0
    if (disposed || !visible || document.hidden) return
    const reduce = isReduced()
    if (!ready) {
      if (!gl.isContextLost() && !linked()) {
        raf = requestAnimationFrame(frame)
        return
      }
      if (!programs.every((item) => resolve(gl, item))) {
        dispose()
        startFallback()
        return
      }
      ready = true
    }
    const s = settings.value
    const minFrameMs = s.maxFps < 60 ? 1000 / s.maxFps : 0
    if (minFrameMs > 0 && last && now - last < minFrameMs - 1) {
      raf = requestAnimationFrame(frame)
      return
    }
    const dt = last ? clamp((now - last) / 1000, 0.001, 0.067) : 1 / 60
    last = now
    if (!reduce) {
      time += dt * s.speed * 0.5
      glyphTime += dt * Math.max(s.speed, 0.15)
    }
    if (introClock < 1) introClock = Math.min(1, introClock + dt / INTRO_SECONDS)
    grainClock += dt
    if (!reduce && grainClock > 1 / 24) {
      grainClock = 0
      frameSeed = (frameSeed + 1) % 97
    }
    updateInput(dt)
    draw()
    const busy = !reduce || introClock < 1 || clicks.length > 0 || trail.length > 0
    if (busy) raf = requestAnimationFrame(frame)
    else last = 0
  }

  // wake admits one pending frame when the renderer can be seen.
  // Repeated events share that frame, and document visibility still gates callbacks
  // arriving after an intersection notification.
  function wake() {
    if (!raf && !disposed && visible && !document.hidden) raf = requestAnimationFrame(frame)
  }

  const locate = (event: PointerEvent) => {
    const rect = container.getBoundingClientRect()
    const x = (event.clientX - rect.left) / Math.max(1, rect.width)
    const y = 1 - (event.clientY - rect.top) / Math.max(1, rect.height)
    const aspect = rect.width / Math.max(1, rect.height)
    pointer.inside = x >= 0 && x <= 1 && y >= 0 && y <= 1
    pointer.x = (x - 0.5) * aspect
    pointer.y = y - 0.5
  }

  // onPointerMove samples pointer trails only for an active, motion-enabled field.
  // Global pointer events outside this component never allocate scramble trail entries
  // for later GPU input.
  const onPointerMove = (event: PointerEvent) => {
    locate(event)
    const s = settings.value
    if (!visible || !pointer.inside || !s.mouseInteraction || isReduced()) return
    const head = trail[0]
    const gap = head ? Math.hypot(pointer.x - head.x, pointer.y - head.y) : Infinity
    if (gap < TRAIL_STEP) return
    if (head && head.age < 0.1) {
      const steps = Math.min(6, Math.floor(gap / (TRAIL_STEP * 2)))
      for (let i = 1; i <= steps; i++) {
        const k = i / (steps + 1)
        trail.unshift({
          x: head.x + (pointer.x - head.x) * k,
          y: head.y + (pointer.y - head.y) * k,
          age: 0,
        })
      }
    }
    trail.unshift({ x: pointer.x, y: pointer.y, age: 0 })
    trail.length = Math.min(trail.length, MAX_TRAIL)
    wake()
  }

  // onPointerDown records a bounded ripple for an active field under the pointer.
  // Reduced-motion and offscreen states reject it before any animation is queued
  // from the global pointer listener.
  const onPointerDown = (event: PointerEvent) => {
    locate(event)
    const s = settings.value
    if (!visible || !pointer.inside || !s.clickEffect || isReduced()) return
    clicks.unshift({ x: pointer.x, y: pointer.y, age: 0 })
    if (clicks.length > MAX_CLICKS) clicks.pop()
    wake()
  }

  const resizeObserver = new ResizeObserver(resize)
  resizeObserver.observe(container)
  const stopActivity = observeVisualActivity(container, (active) => {
    // Cancel the pending frame immediately when hidden; retained shader state
    // resumes with a fresh clock instead of integrating time spent offscreen.
    visible = active
    cancelAnimationFrame(raf)
    raf = 0
    last = 0
    if (active) wake()
  })
  const stopMotion = observeReducedMotion((reduced) => {
    mediaReduced = reduced
    if (isReduced()) {
      // Drop transient motion when the system preference changes; the next
      // visible frame publishes the static field without leaving an animation loop.
      introClock = 1
      clicks.length = 0
      trail.length = 0
    }
    wake()
  })
  window.addEventListener('pointermove', onPointerMove, { passive: true })
  window.addEventListener('pointerdown', onPointerDown, { passive: true })
  resize()
  wakeHandler = wake

  const dispose = () => {
    if (disposed) return
    disposed = true
    cancelAnimationFrame(raf)
    wakeHandler = null
    resizeObserver.disconnect()
    stopActivity()
    stopMotion()
    window.removeEventListener('pointermove', onPointerMove)
    window.removeEventListener('pointerdown', onPointerDown)
    ;[fieldTarget, haloA, haloB].forEach((target) => {
      target.textures.forEach((texture) => gl.deleteTexture(texture))
      gl.deleteFramebuffer(target.framebuffer)
    })
    if (atlas) gl.deleteTexture(atlas.texture)
    gl.deleteVertexArray(vao)
    if (canvas.isConnected) {
      release()
    } else {
      programs.forEach((item) => gl.deleteProgram(item.program))
      gl.getExtension('WEBGL_lose_context')?.loseContext()
    }
  }

  teardown = dispose
}

onMounted(setup)

onUnmounted(() => {
  teardown?.()
  teardown = null
  teardownFallback?.()
  teardownFallback = null
})

watch(settings, () => {
  wakeHandler?.()
})
</script>

<template>
  <div ref="containerRef" :class="['gradient-ascii-container', className]" :style="style">
    <canvas
      v-show="!usesFallback"
      ref="canvasRef"
      class="gradient-ascii-canvas"
      aria-hidden="true"
    />
    <canvas
      v-show="usesFallback"
      ref="fallbackCanvasRef"
      class="gradient-ascii-canvas gradient-ascii-fallback-canvas"
      aria-hidden="true"
    />
  </div>
</template>

<style>
.gradient-ascii-container {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
}

.gradient-ascii-canvas {
  position: absolute;
  inset: 0;
  display: block;
  width: 100%;
  height: 100%;
}
</style>
