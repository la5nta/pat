// Persist map zoom across reloads. sessionStorage is per-tab, enough to
// remember a view preference without keeping long-term state.

/** Saved zoom for key, clamped to [min, max], or null when absent/invalid. */
export function loadZoom(key, { min = 0, max = 22 } = {}) {
  try {
    const raw = sessionStorage.getItem(key);
    if (raw === null) {
      return null;
    }
    const value = Number(raw);
    if (!Number.isFinite(value)) {
      return null;
    }
    return Math.min(Math.max(value, min), max);
  } catch (e) {
    return null;
  }
}

/** Save zoom for key. Storage may be unavailable (e.g. private modes). */
function saveZoom(key, zoom) {
  try {
    sessionStorage.setItem(key, String(zoom));
  } catch (e) {
    // Zoom persistence is optional; ignore storage failures.
  }
}

/**
 * Remember the zoom the user chooses on map, so loadZoom() can restore it the
 * next time the map is opened.
 *
 * Only zoom changes that originate from the user are stored: programmatic
 * camera moves (jumpTo, fitBounds, easeTo) fire their events without an
 * originalEvent. Controls such as NavigationControl do forward their click
 * event, so the zoom buttons are included. Keyboard zoom eases without event
 * data and is therefore not remembered.
 *
 * Returns a disable() that stops listening.
 */
export function persistZoom(map, key) {
  let userZoom = false;
  const onZoomStart = (e) => {
    if (e.originalEvent) {
      userZoom = true;
    }
  };
  const onMoveEnd = () => {
    if (userZoom) {
      saveZoom(key, map.getZoom());
      userZoom = false;
    }
  };
  map.on('zoomstart', onZoomStart);
  map.on('moveend', onMoveEnd);
  return {
    disable() {
      map.off('zoomstart', onZoomStart);
      map.off('moveend', onMoveEnd);
    },
  };
}
