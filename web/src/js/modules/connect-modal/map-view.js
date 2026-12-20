import $ from 'jquery';
import { createMap, webgl2Available } from '../map/basemap';
import { mapColor } from '../map/colors';
import { loadZoom, persistZoom } from '../map/zoom-storage';
import { watchPosition } from '../position/index.js';
import { bandSummary, channelScheme, summarizeGateways } from './gateways';
import { GRADIENT_STEPS, qualityBadgeColors, qualityBadgeKey, qualityColor } from './quality';

// Gateway positions are grid square centres, so neighbouring gateways can be
// closer together than their badges are wide. The basemap has no detail beyond
// ~z7, but two extra steps let such badges be separated by zooming in.
const MAX_ZOOM = 10;
// Resting view: roughly half of Europe by area at mid latitudes. Used unless
// the operator has already chosen a zoom, which takes precedence.
const DEFAULT_ZOOM = 3;
const ZOOM_KEY = 'pat.rmsMap.zoom';
const STATIONS_SOURCE = 'stations';
const STATIONS_LAYER = 'stations';
const CLUSTERS_LAYER = 'stations-clusters';
const CLUSTER_COUNT_LAYER = 'stations-cluster-count';
const OWN_SOURCE = 'own-position';

const CLUSTER_RADIUS = 50;
const CLUSTER_MAX_ZOOM = 6;

const emptyCollection = () => ({ type: 'FeatureCollection', features: [] });

/**
 * MapLibre expression for a link-quality value, matching qualityColor(). The
 * gradient stops are 10 wide, so they line up with the discrete buckets the
 * colors were defined in.
 */
function qualityCircleColor(input) {
  const colors = qualityBadgeColors();
  const value = ['coalesce', input, -1];
  const stops = [];
  for (let bucket = 1; bucket < GRADIENT_STEPS; bucket++) {
    stops.push(10 + bucket * 10, colors[`badge-q${bucket}`]);
  }
  return [
    'case',
    ['==', value, -1],
    colors['badge-none'],
    ['<=', value, 10],
    colors['badge-unusable'],
    ['step', value, colors['badge-q0'], ...stops],
  ];
}

/**
 * Map collision priority: gateways with a channel for the selected transport
 * first, then by best quality. Unpredicted gateways tie, leaving source order.
 */
function placementSortKey(gateway, scheme) {
  const matchesTransport = gateway.channels.some(
    (channel) => channelScheme(channel.url) === scheme
  );
  const within = gateway.quality == null ? 1000 : 100 - gateway.quality;
  return (matchesTransport ? 0 : 1) * 10000 + within;
}

/** Button label for a channel, e.g. "20m · Data2G · 67%". */
function channelLabel(channel) {
  const parts = [];
  if (channel.band) {
    parts.push(channel.band);
  }
  if (channel.modes) {
    parts.push(channel.modes);
  }
  const quality = channel.prediction == null ? null : channel.prediction.link_quality;
  if (quality != null) {
    parts.push(`${quality}%`);
  }
  return parts.length ? parts.join(' · ') : 'Select channel';
}

/** Draw a rounded rectangle sprite; stretched to fit the callsign text. */
function badgeSprite(color) {
  const width = 48;
  const height = 24;
  const radius = 7;
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  ctx.fillStyle = color;
  ctx.beginPath();
  // Manual path: ctx.roundRect is not available in all supported browsers.
  ctx.moveTo(radius, 0);
  ctx.lineTo(width - radius, 0);
  ctx.arcTo(width, 0, width, height, radius);
  ctx.lineTo(width, height - radius);
  ctx.arcTo(width, height, 0, height, radius);
  ctx.lineTo(radius, height);
  ctx.arcTo(0, height, 0, 0, radius);
  ctx.lineTo(0, radius);
  ctx.arcTo(0, 0, width, 0, radius);
  ctx.closePath();
  ctx.fill();
  return ctx.getImageData(0, 0, width, height);
}

/**
 * MapLibre control that toggles the maximized layout. It is a control group of
 * its own, so it stacks below the zoom buttons and inherits their styling.
 */
class MaximizeControl {
  constructor(onToggle) {
    this.onToggle = onToggle;
    this.container = null;
    this.button = null;
    this.onButtonClick = () => this.onToggle();
  }

  onAdd() {
    this.container = document.createElement('div');
    this.container.className = 'maplibregl-ctrl maplibregl-ctrl-group';

    this.button = document.createElement('button');
    this.button.type = 'button';
    this.button.className = 'pat-map-maximize-button';
    this.button.addEventListener('click', this.onButtonClick);
    this.container.appendChild(this.button);

    this.update(false);
    return this.container;
  }

  onRemove() {
    if (this.button) {
      this.button.removeEventListener('click', this.onButtonClick);
    }
    this.container = null;
    this.button = null;
  }

  update(maximized) {
    if (!this.button) {
      return;
    }
    const label = maximized ? 'Restore map' : 'Maximize map';
    this.button.setAttribute('title', label);
    this.button.setAttribute('aria-label', label);
    this.button.setAttribute('aria-pressed', maximized ? 'true' : 'false');
  }
}

/**
 * Offline map view of the RMS list.
 *
 * Gateways are clustered when they are close together at the current zoom;
 * clusters can be clicked to zoom in. Individually visible gateways render as
 * a callsign badge at their true position, colored by the best predicted link
 * quality of their listed channels. A badge that would collide with another is
 * dropped and only reappears after zooming in, so gateways close together are
 * not all visible at every zoom level.
 */
class MapView {
  constructor() {
    this.map = null;
    this.container = null;
    this.gateways = new Map();
    this.pendingData = null;
    this.pendingScheme = null;
    this.currentFeatures = [];
    this.pendingOwnPosition = null;
    this.ownCentered = false;
    this.userMoved = false;
    this.ownPositionWatch = null;
    this.popup = null;
    this.popupKey = null;
    this.layoutBound = false;
    this.maximized = false;
    this.maximizeControl = null;
    this.onSelect = null;
    this.onUseChannel = null;
    // Returns the channel to offer for a gateway, or null to offer none.
    this.useChannelFor = null;
  }

  /** Returns false when the map cannot be created. */
  init(root) {
    this.$tableWrap = root.find('#rmslist-table-wrap');
    this.$mapWrap = root.find('#rmslist-map-wrap');
    this.$modal = root.closest('.modal');
    this.container = root.find('#rmslist-map')[0];
    if (!this.layoutBound) {
      $(window).on('resize orientationchange', () => this.resize());
      this.layoutBound = true;
    }
    this.available = Boolean(this.container && window.maplibregl && webgl2Available());
    return this.available;
  }

  ensureMap() {
    if (this.map) {
      return true;
    }
    if (!this.available) {
      return false;
    }

    try {
      const savedZoom = loadZoom(ZOOM_KEY, { max: MAX_ZOOM });
      this.map = createMap(this.container, {
        center: [10, 25],
        zoom: savedZoom === null ? DEFAULT_ZOOM : savedZoom,
        maxZoom: MAX_ZOOM,
        sources: {
          [STATIONS_SOURCE]: {
            type: 'geojson',
            data: emptyCollection(),
            cluster: true,
            clusterRadius: CLUSTER_RADIUS,
            clusterMaxZoom: CLUSTER_MAX_ZOOM,
            clusterProperties: {
              maxQuality: ['max', ['coalesce', ['get', 'quality'], -1]],
            },
          },
          [OWN_SOURCE]: { type: 'geojson', data: emptyCollection() },
        },
        layers: [
          this.clustersLayer(),
          this.clusterCountLayer(),
          this.badgesLayer(),
          this.ownPositionLayer(),
        ],
      });

      this.maximizeControl = new MaximizeControl(() => this.setMaximized(!this.maximized));
      this.map.addControl(this.maximizeControl, 'top-right');

      this.map.on('click', CLUSTERS_LAYER, (e) => this.expandCluster(e.features[0]));
      this.map.on('click', STATIONS_LAYER, (e) => this.openPopup(e.features[0]));
      [CLUSTERS_LAYER, STATIONS_LAYER].forEach((layer) => {
        this.map.on('mouseenter', layer, () => {
          this.container.style.cursor = 'pointer';
        });
        this.map.on('mouseleave', layer, () => {
          this.container.style.cursor = '';
        });
      });
      this.map.on('load', () => {
        this.addBadgeSprites();
        if (this.pendingData) {
          this.applyData(this.pendingData, this.pendingScheme);
        }
        if (this.pendingOwnPosition) {
          this.updateOwnSource(this.pendingOwnPosition);
        }
      });

      // Only user-initiated camera changes stop the first own-position centring;
      // programmatic jumpTo calls must not.
      ['dragstart', 'zoomstart'].forEach((event) => {
        this.map.on(event, (e) => {
          if (e.originalEvent) {
            this.userMoved = true;
          }
        });
      });
      this.zoomPersist = persistZoom(this.map, ZOOM_KEY);
    } catch (e) {
      console.error('Failed to initialize RMS map', e);
      if (this.map) {
        this.map.remove();
        this.map = null;
      }
      return false;
    }

    return true;
  }

  resize() {
    if (this.map && this.container && this.container.offsetParent) {
      this.map.resize();
    }
  }

  /**
   * Reveal the map, creating it on first use. Returns false when WebGL is
   * unavailable, leaving the caller to keep the list view in place.
   */
  show(data, scheme) {
    if (!this.ensureMap()) {
      return false;
    }
    this.$tableWrap.toggle(false);
    this.$mapWrap.toggle(true);
    this.setData(data, scheme);
    this.resize();
    const wrap = this.$mapWrap[0];
    if (wrap && wrap.scrollIntoView) {
      wrap.scrollIntoView({ block: 'nearest' });
    }
    this.startOwnPositionWatch();
    return true;
  }

  hide() {
    this.setMaximized(false);
    this.$tableWrap.toggle(true);
    this.$mapWrap.toggle(false);
  }

  /**
   * Give the map the whole modal, hiding the connect form and buttons but
   * keeping the RMS filters. Always reset when the map is hidden or left, so
   * a reopened modal starts in the normal layout.
   */
  setMaximized(maximized) {
    if (this.maximized === maximized) {
      return;
    }
    this.maximized = maximized;
    if (this.$modal) {
      this.$modal.toggleClass('connect-maximized', maximized);
      this.$modal.children('.modal-dialog').toggleClass('modal-lg', maximized);
    }
    if (this.maximizeControl) {
      this.maximizeControl.update(maximized);
    }
    this.resize();
  }

  /** Hide the map and stop everything it started while it was open. */
  reset() {
    this.hide();
    this.stopOwnPositionWatch();
    this.closePopup();
  }

  setData(data, scheme) {
    this.pendingData = data;
    this.pendingScheme = scheme;
    if (this.map && this.map.isStyleLoaded()) {
      this.applyData(data, scheme);
    }
  }

  applyData(data, scheme) {
    this.gateways = summarizeGateways(data);
    this.currentFeatures = Array.from(this.gateways.values()).map((gateway) => ({
      type: 'Feature',
      geometry: { type: 'Point', coordinates: [gateway.lon, gateway.lat] },
      properties: {
        key: gateway.key,
        callsign: gateway.callsign,
        badge: qualityBadgeKey(gateway.quality),
        quality: gateway.quality,
        sortKey: placementSortKey(gateway, scheme),
      },
    }));
    this.map.getSource(STATIONS_SOURCE).setData({
      type: 'FeatureCollection',
      features: this.currentFeatures,
    });
    this.refreshPopup();
  }

  expandCluster(feature) {
    const source = this.map.getSource(STATIONS_SOURCE);
    source.getClusterExpansionZoom(feature.properties.cluster_id).then((zoom) => {
      this.map.easeTo({
        center: feature.geometry.coordinates,
        zoom: Math.min(zoom, MAX_ZOOM),
      });
    });
  }

  startOwnPositionWatch() {
    this.userMoved = false;
    this.ownCentered = false;
    if (!this.ownPositionWatch) {
      this.ownPositionWatch = watchPosition((position) => this.setOwnPosition(position));
    }
    // Reopening the map should return to the operator view even when the
    // watcher is a one-shot (GPSd/configured locator) and may not fire again.
    if (this.pendingOwnPosition) {
      this.centerOnOwnPosition(this.pendingOwnPosition);
    }
  }

  stopOwnPositionWatch() {
    if (this.ownPositionWatch) {
      this.ownPositionWatch.stop();
      this.ownPositionWatch = null;
    }
  }

  setOwnPosition(position) {
    this.pendingOwnPosition = position;
    if (!this.map) {
      return;
    }
    this.updateOwnSource(position);
    if (!this.ownCentered && !this.userMoved) {
      this.centerOnOwnPosition(position);
    }
  }

  centerOnOwnPosition(position) {
    if (!this.map) {
      return;
    }
    this.ownCentered = true;
    const savedZoom = loadZoom(ZOOM_KEY, { max: MAX_ZOOM });
    this.map.jumpTo({
      center: [position.lon, position.lat],
      zoom: savedZoom === null ? DEFAULT_ZOOM : savedZoom,
    });
  }

  updateOwnSource(position) {
    const source = this.map.getSource(OWN_SOURCE);
    if (!source) {
      return;
    }
    source.setData({
      type: 'FeatureCollection',
      features: [
        {
          type: 'Feature',
          geometry: { type: 'Point', coordinates: [position.lon, position.lat] },
          properties: {},
        },
      ],
    });
  }

  openPopup(feature) {
    this.closePopup();
    const gateway = this.gateways.get(feature.properties.key);
    if (!gateway) {
      return;
    }

    this.popupKey = feature.properties.key;
    this.popup = new window.maplibregl.Popup({
      closeButton: true,
      maxWidth: '260px',
    })
      .setLngLat(feature.geometry.coordinates)
      .setDOMContent(this.popupContent(gateway)[0])
      .addTo(this.map);
  }

  popupContent(gateway) {
    const content = $('<div class="rms-map-popup">');
    content.append($('<strong>').text(gateway.callsign));
    content.append(
      $('<div class="rms-map-popup-detail">').text(Array.from(gateway.modes).join(', '))
    );

    const bands = bandSummary(gateway);
    if (bands.length) {
      const chips = $('<div class="rms-map-popup-bands">');
      bands.forEach(({ band, quality }) => {
        chips.append(
          $('<span class="rms-band-badge">')
            .text(band)
            .css('background-color', qualityColor(quality))
        );
      });
      content.append(chips);
    }

    if (gateway.quality != null) {
      this.appendDetail(content, 'Best quality: ', gateway.quality + '%');
    }

    const action = this.popupActions(gateway);
    if (action.children().length) {
      content.append(action);
    }

    return content;
  }

  refreshPopup() {
    if (!this.popup || !this.popupKey) {
      return;
    }
    const gateway = this.gateways.get(this.popupKey);
    if (!gateway) {
      this.closePopup();
      return;
    }
    this.popup
      .setLngLat([gateway.lon, gateway.lat])
      .setDOMContent(this.popupContent(gateway)[0]);
  }

  popupActions(gateway) {
    const action = $('<div class="rms-map-popup-action">');
    const channel =
      gateway.channels.length === 1
        ? gateway.channels[0]
        : this.useChannelFor && this.useChannelFor(gateway);

    if (channel && channel.url) {
      action.append(
        $('<button type="button" class="btn btn-primary btn-xs btn-block">')
          .text(channelLabel(channel))
          .on('click', () => {
            this.closePopup();
            this.setMaximized(false);
            if (this.onUseChannel) {
              this.onUseChannel(channel);
            }
          })
      );
    }

    if (gateway.channels.length > 1) {
      action.append(
        $('<button type="button" class="btn btn-default btn-xs btn-block">')
          .toggleClass('rms-map-popup-secondary', Boolean(channel))
          .text(`Show ${gateway.channels.length} channels`)
          .on('click', () => {
            this.closePopup();
            this.setMaximized(false);
            if (this.onSelect) {
              this.onSelect(gateway.channels);
            }
          })
      );
    }

    return action;
  }

  appendDetail(content, label, value) {
    content.append(
      $('<div class="rms-map-popup-detail">')
        .append($('<span class="text-muted">').text(label))
        .append(document.createTextNode(value))
    );
  }

  closePopup() {
    if (this.popup) {
      this.popup.remove();
      this.popup = null;
    }
    this.popupKey = null;
  }

  addBadgeSprites() {
    Object.entries(qualityBadgeColors()).forEach(([name, color]) => {
      this.map.addImage(name, badgeSprite(color), { pixelRatio: 2 });
    });
  }

  clustersLayer() {
    return {
      id: CLUSTERS_LAYER,
      type: 'circle',
      source: STATIONS_SOURCE,
      filter: ['has', 'point_count'],
      paint: {
        'circle-color': qualityCircleColor(['get', 'maxQuality']),
        'circle-opacity': 0.9,
        'circle-radius': ['step', ['get', 'point_count'], 12, 10, 16, 50, 22],
        'circle-stroke-color': mapColor('--map-marker-stroke'),
        'circle-stroke-width': 1.5,
      },
    };
  }

  clusterCountLayer() {
    return {
      id: CLUSTER_COUNT_LAYER,
      type: 'symbol',
      source: STATIONS_SOURCE,
      filter: ['has', 'point_count'],
      layout: {
        'text-field': ['get', 'point_count_abbreviated'],
        'text-font': ['Noto Sans Regular'],
        'text-size': 11,
        'text-allow-overlap': true,
      },
      paint: {
        'text-color': mapColor('--map-badge-text'),
      },
    };
  }

  badgesLayer() {
    return {
      id: STATIONS_LAYER,
      type: 'symbol',
      source: STATIONS_SOURCE,
      filter: ['!', ['has', 'point_count']],
      layout: {
        'icon-image': ['get', 'badge'],
        'icon-text-fit': 'both',
        'icon-text-fit-padding': [2, 4, 2, 4],
        'symbol-sort-key': ['get', 'sortKey'],
        'text-field': ['get', 'callsign'],
        'text-font': ['Noto Sans Regular'],
        'text-size': ['interpolate', ['linear'], ['zoom'], 1, 8, 5, 11],
        'text-padding': 2,
      },
      paint: {
        'text-color': mapColor('--map-badge-text'),
      },
    };
  }

  ownPositionLayer() {
    return {
      id: 'own-position',
      type: 'circle',
      source: OWN_SOURCE,
      paint: {
        'circle-radius': 6,
        'circle-color': mapColor('--map-own-position'),
        'circle-stroke-color': mapColor('--map-marker-stroke'),
        'circle-stroke-width': 2,
      },
    };
  }
}

export { MapView };
