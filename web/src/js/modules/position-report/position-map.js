import $ from 'jquery';
import { createMap, webgl2Available } from '../map/basemap';
import { mapColor } from '../map/colors';
import { loadZoom, persistZoom } from '../map/zoom-storage';

const DEFAULT_CENTER = [0, 20];
const DEFAULT_ZOOM = 1.3;
// The basemap data (Natural Earth 1:50m) carries no detail beyond ~z7, but
// overzooming one step keeps nearby city labels readable around the position.
const MAX_ZOOM = 8;
const ZOOM_KEY = 'pat.positionMap.zoom';
// Regional view for reviewing a position: the basemap has no local detail, so
// a closer view only shows a mostly empty area.
const INITIAL_ZOOM = 5;

function wrapLongitude(lng) {
  return ((lng + 540) % 360) - 180;
}

/**
 * Map for the position report modal: shows (and lets the user set) the
 * position that is about to be reported.
 *
 * The lat/lon inputs are the source of truth for a manually chosen position;
 * external updates (GPS, configured locator) move the marker without touching
 * them.
 */
class PositionMap {
  constructor() {
    this.map = null;
    this.marker = null;
    // Called with nothing when the user picks a position (drag or click).
    this.onManualSet = null;
  }

  /** Check whether the map can be created, without creating it. */
  init($container) {
    this.$container = $container;
    this.$lat = $container.find('#pos_lat');
    this.$lon = $container.find('#pos_long');
    this.container = $container.find('#posMap')[0];
    this.available = Boolean(this.container && window.maplibregl && webgl2Available());
    return this.available;
  }

  /** Create the map on first use, so it does not load until the modal opens. */
  ensureMap() {
    if (this.map) {
      return true;
    }
    if (!this.available) {
      return false;
    }
    try {
      this.map = createMap(this.container, {
        center: DEFAULT_CENTER,
        zoom: DEFAULT_ZOOM,
        maxZoom: MAX_ZOOM,
      });
      this.map.on('click', (e) => this.setFromLngLat(e.lngLat));
      this.zoomPersist = persistZoom(this.map, ZOOM_KEY);
    } catch (e) {
      console.error('Failed to initialize position map', e);
      if (this.map) {
        this.map.remove();
        this.map = null;
      }
      return false;
    }
    return true;
  }

  show() {
    if (!this.ensureMap()) {
      return false;
    }
    this.map.resize();
    const position = this.readInputs();
    if (position) {
      this.setPosition(position.lat, position.lon, { center: true });
    }
    return true;
  }

  readInputs() {
    const lat = parseFloat(this.$lat.val());
    const lon = parseFloat(this.$lon.val());
    if (!isFinite(lat) || !isFinite(lon)) {
      return null;
    }
    return { lat, lon };
  }

  /** Update from an external source. Does not touch the inputs. */
  setPosition(lat, lon, { center = false } = {}) {
    if (!this.map) {
      return;
    }
    this.ensureMarker(lat, lon).setLngLat([lon, lat]);
    if (center) {
      const savedZoom = loadZoom(ZOOM_KEY, { max: MAX_ZOOM });
      this.map.jumpTo({
        center: [lon, lat],
        zoom: savedZoom === null ? INITIAL_ZOOM : savedZoom,
      });
    }
  }

  ensureMarker(lat, lon) {
    if (!this.marker) {
      // setLngLat before addTo: an unset position breaks the marker update.
      this.marker = new window.maplibregl.Marker({
        draggable: true,
        color: mapColor('--map-own-position'),
      })
        .setLngLat([lon, lat])
        .addTo(this.map);
      this.marker.on('dragend', () => this.setFromLngLat(this.marker.getLngLat()));
    }
    return this.marker;
  }

  setFromLngLat(lngLat) {
    const lat = lngLat.lat;
    const lon = wrapLongitude(lngLat.lng);
    this.ensureMarker(lat, lon).setLngLat([lon, lat]);
    // Write the inputs back, then notify; the fields are the source of truth
    // for a manually chosen position.
    this.$lat.val(lat.toFixed(6));
    this.$lon.val(lon.toFixed(6));
    if (this.onManualSet) {
      this.onManualSet();
    }
  }
}

export { PositionMap };
