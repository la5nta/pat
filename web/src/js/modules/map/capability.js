// MapLibre GL JS (v3+) requires WebGL2 and no longer exposes supported().
export function webgl2Available() {
  try {
    return !!document.createElement('canvas').getContext('webgl2');
  } catch (e) {
    return false;
  }
}
