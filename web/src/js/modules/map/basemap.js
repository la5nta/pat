// Shared offline basemap for Pat's map views: Natural Earth GeoJSON bundled
// with Pat, rendered by MapLibre GL JS. The style is deliberately simple and
// capped at the detail level of the data (see web/scripts/build-basemap).

import { mapColor } from './colors';

export { webgl2Available } from './capability';

const GLYPHS = 'dist/static/fonts/{fontstack}/{range}.pbf';

/**
 * Create a map with the shared basemap, plus any view specific sources and
 * layers (appended last, so they render on top of the basemap).
 */
export function createMap(container, { center, zoom, maxZoom, sources = {}, layers = [] }) {
  const water = mapColor('--map-water');
  const land = mapColor('--map-land');
  const border = mapColor('--map-country-border');
  const label = mapColor('--map-label');
  const labelMinor = mapColor('--map-label-minor');
  const halo = mapColor('--map-label-halo');
  const map = new window.maplibregl.Map({
    container,
    style: {
      version: 8,
      glyphs: GLYPHS,
      sources: {
        countries: {
          type: 'geojson',
          data: 'dist/static/basemap/countries.geojson',
        },
        places: {
          type: 'geojson',
          data: 'dist/static/basemap/places.geojson',
        },
        country_labels: {
          type: 'geojson',
          data: 'dist/static/basemap/country_labels.geojson',
        },
        island_polys: {
          type: 'geojson',
          data: 'dist/static/basemap/island_polys.geojson',
        },
        island_labels: {
          type: 'geojson',
          data: 'dist/static/basemap/island_labels.geojson',
        },
        ...sources,
      },
      layers: [
        {
          id: 'background',
          type: 'background',
          paint: { 'background-color': water },
        },
        {
          id: 'countries',
          type: 'fill',
          source: 'countries',
          paint: { 'fill-color': land },
        },
        {
          id: 'island-fill',
          type: 'fill',
          source: 'island_polys',
          paint: { 'fill-color': land },
        },
        {
          id: 'borders',
          type: 'line',
          source: 'countries',
          paint: { 'line-color': border, 'line-width': 0.6 },
        },
        {
          id: 'cities',
          type: 'symbol',
          source: 'places',
          minzoom: 1.5,
          filter: ['<=', ['get', 'SCALERANK'], 4],
          layout: {
            'text-field': ['get', 'NAME'],
            'text-font': ['Noto Sans Regular'],
            'text-size': ['interpolate', ['linear'], ['zoom'], 2, 10, 5, 12],
            'text-anchor': 'top',
          },
          paint: {
            'text-color': label,
            'text-halo-color': halo,
            'text-halo-width': 1,
          },
        },
        {
          id: 'cities-local',
          type: 'symbol',
          source: 'places',
          minzoom: 5,
          filter: ['<=', ['get', 'SCALERANK'], 7],
          layout: {
            'text-field': ['get', 'NAME'],
            'text-font': ['Noto Sans Regular'],
            'text-size': 12,
            'text-anchor': 'top',
          },
          paint: {
            'text-color': labelMinor,
            'text-halo-color': halo,
            'text-halo-width': 1,
          },
        },
        {
          id: 'cities-detail',
          type: 'symbol',
          source: 'places',
          minzoom: 7,
          filter: ['all', ['>', ['get', 'SCALERANK'], 7], ['<=', ['get', 'SCALERANK'], 9]],
          layout: {
            'text-field': ['get', 'NAME'],
            'text-font': ['Noto Sans Regular'],
            'text-size': ['interpolate', ['linear'], ['zoom'], 7, 10, 8, 11],
            'text-anchor': 'top',
            'text-padding': 2,
            'symbol-sort-key': ['get', 'SCALERANK'],
          },
          paint: {
            'text-color': labelMinor,
            'text-halo-color': halo,
            'text-halo-width': 1,
          },
        },
        {
          id: 'cities-detail-local',
          type: 'symbol',
          source: 'places',
          minzoom: 8,
          filter: ['>=', ['get', 'SCALERANK'], 10],
          layout: {
            'text-field': ['get', 'NAME'],
            'text-font': ['Noto Sans Regular'],
            'text-size': 11,
            'text-anchor': 'top',
            'text-padding': 2,
          },
          paint: {
            'text-color': labelMinor,
            'text-halo-color': halo,
            'text-halo-width': 1,
          },
        },
        {
          id: 'country-names',
          type: 'symbol',
          source: 'country_labels',
          minzoom: 1.5,
          filter: ['<=', ['get', 'LABELRANK'], 3],
          layout: {
            'text-field': ['get', 'ADMIN'],
            'text-font': ['Noto Sans Regular'],
            'text-size': ['interpolate', ['linear'], ['zoom'], 1.5, 9, 4, 11, 6, 12],
            'text-letter-spacing': 0.05,
            'text-max-width': 6,
            'text-transform': 'uppercase',
            'text-padding': 3,
            'symbol-sort-key': ['get', 'LABELRANK'],
          },
          paint: {
            'text-color': label,
            'text-halo-color': halo,
            'text-halo-width': 1,
          },
        },
        {
          id: 'country-names-local',
          type: 'symbol',
          source: 'country_labels',
          minzoom: 5,
          filter: ['>', ['get', 'LABELRANK'], 3],
          layout: {
            'text-field': ['get', 'ADMIN'],
            'text-font': ['Noto Sans Regular'],
            'text-size': ['interpolate', ['linear'], ['zoom'], 5, 10, 8, 11],
            'text-letter-spacing': 0.05,
            'text-max-width': 6,
            'text-transform': 'uppercase',
            'text-padding': 3,
            'symbol-sort-key': ['get', 'LABELRANK'],
          },
          paint: {
            'text-color': label,
            'text-halo-color': halo,
            'text-halo-width': 1,
          },
        },
        {
          id: 'island-names',
          type: 'symbol',
          source: 'island_labels',
          minzoom: 4,
          filter: ['<=', ['get', 'MIN_LABEL'], 5],
          layout: {
            'text-field': ['get', 'LABEL'],
            'text-font': ['Noto Sans Regular'],
            'text-size': ['interpolate', ['linear'], ['zoom'], 4, 9, 6, 11],
            'text-anchor': 'top',
            'text-max-width': 6,
            'text-padding': 2,
            'symbol-sort-key': ['get', 'SCALERANK'],
          },
          paint: {
            'text-color': labelMinor,
            'text-halo-color': halo,
            'text-halo-width': 1,
          },
        },
        {
          id: 'island-names-local',
          type: 'symbol',
          source: 'island_labels',
          minzoom: 5.5,
          filter: ['>', ['get', 'MIN_LABEL'], 5],
          layout: {
            'text-field': ['get', 'LABEL'],
            'text-font': ['Noto Sans Regular'],
            'text-size': ['interpolate', ['linear'], ['zoom'], 5.5, 9, 8, 10],
            'text-anchor': 'top',
            'text-max-width': 6,
            'text-padding': 2,
            'symbol-sort-key': ['get', 'SCALERANK'],
          },
          paint: {
            'text-color': labelMinor,
            'text-halo-color': halo,
            'text-halo-width': 1,
          },
        },
        // View-specific layers go last so dynamic labels (e.g. RMS callsigns)
        // render above the basemap labels and take collision priority.
        ...layers,
      ],
    },
    center,
    zoom,
    maxZoom,
    attributionControl: false,
  });

  map.addControl(
    new window.maplibregl.AttributionControl({
      compact: true,
      customAttribution: 'Natural Earth',
    })
  );
  map.addControl(new window.maplibregl.NavigationControl({ showCompass: false }), 'top-right');

  // MapLibre filters cannot reference the current zoom, so refresh the island
  // label filters on zoom changes to honor each feature's MIN_LABEL/MAX_LABEL.
  const updateIslandLabelFilters = () => {
    const zoom = map.getZoom();
    const zoomRange = () => [
      ['<=', ['get', 'MIN_LABEL'], zoom],
      ['>=', ['get', 'MAX_LABEL'], zoom],
    ];
    map.setFilter('island-names', [
      'all',
      ...zoomRange(),
      ['<=', ['get', 'MIN_LABEL'], 5],
    ]);
    map.setFilter('island-names-local', [
      'all',
      ...zoomRange(),
      ['>', ['get', 'MIN_LABEL'], 5],
    ]);
  };
  map.on('load', updateIslandLabelFilters);
  map.on('zoomend', updateIslandLabelFilters);

  return map;
}
