// Link quality → color. Shared by the RMS map badges and the popover band
// chips, so the same gateway always renders in the same color.
//
// Quality is colored as a gradient in discrete steps. The number of steps
// trades smoothness against the number of badge sprites the map has to
// generate.

import { mapColor, mapColorRgb } from '../map/colors';

export const GRADIENT_STEPS = 9;

const USABLE_THRESHOLD = 10;

function lerp(from, to, t) {
  return Math.round(from + (to - from) * t);
}

function gradientColor(bucket, low, mid, high) {
  const t = bucket / (GRADIENT_STEPS - 1);
  const [from, to] = t <= 0.5 ? [low, mid] : [mid, high];
  const s = t <= 0.5 ? t * 2 : (t - 0.5) * 2;
  return `rgb(${lerp(from[0], to[0], s)},${lerp(from[1], to[1], s)},${lerp(from[2], to[2], s)})`;
}

/** Named colors, one per sprite the map needs to register. */
export function qualityBadgeColors() {
  const low = mapColorRgb('--map-quality-low');
  const mid = mapColorRgb('--map-quality-mid');
  const high = mapColorRgb('--map-quality-high');
  const colors = {
    'badge-none': mapColor('--map-quality-none'),
    'badge-unusable': mapColor('--map-quality-unusable'),
  };
  for (let bucket = 0; bucket < GRADIENT_STEPS; bucket++) {
    colors[`badge-q${bucket}`] = gradientColor(bucket, low, mid, high);
  }
  return colors;
}

/** The badge sprite name for a link quality (null when unpredicted). */
export function qualityBadgeKey(quality) {
  if (quality == null) {
    return 'badge-none';
  }
  if (quality <= USABLE_THRESHOLD) {
    return 'badge-unusable';
  }
  const t = Math.min((quality - USABLE_THRESHOLD) / (100 - USABLE_THRESHOLD), 1);
  const bucket = Math.min(Math.floor(t * GRADIENT_STEPS), GRADIENT_STEPS - 1);
  return `badge-q${bucket}`;
}

/** CSS color for a link quality. */
export function qualityColor(quality) {
  return qualityBadgeColors()[qualityBadgeKey(quality)];
}
