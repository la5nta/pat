// Gateway summaries derived from the filtered RMS list. Pure: no DOM, no map.
//
// A gateway (callsign) usually has several channels (bands/modes). A callsign
// can also have channels on different gridsquares, i.e. at different physical
// sites; those are summarised separately so the map does not collapse them
// into one marker. The map badge and the popover both need the same summary:
// the modes a site offers, the best predicted link quality per band, and which
// channel to offer for quick connect.

/** URL scheme of a connect URI, e.g. "ardop" for "ardop:///LA5NTA?freq=..." */
export function channelScheme(url) {
  try {
    return new URL(url).protocol.slice(0, -1);
  } catch {
    return null;
  }
}

/**
 * The scheme an RMS gateway advertises for a transport selection.
 *
 * The transport values are connect URI schemes themselves, but the AX.25
 * engine variants (ax25+linux and friends) share the plain "ax25" scheme that
 * gateways advertise. This matching is best effort: the mode filter is the
 * reliable way to narrow the result set.
 */
export function transportScheme(transport) {
  return transport ? transport.split('+')[0].toLowerCase() : null;
}

function linkQuality(channel) {
  return channel.prediction == null ? null : channel.prediction.link_quality;
}

function frequency(channel) {
  return channel.freq == null ? 0 : Number(channel.freq.hz);
}

/**
 * Key identifying one gateway site: a callsign at one position.
 *
 * The RMS list has callsigns with channels on different gridsquares (e.g. a
 * main and a remote site), and those must be rendered as distinct map markers
 * rather than collapsed into one callsign.
 */
function gatewayKey(rms) {
  return `${rms.callsign}|${rms.lat}|${rms.lon}`;
}

/**
 * Group the RMS list by callsign and position.
 *
 * Returns a Map of key → gateway:
 *   { key, callsign, lat, lon, channels,
 *     modes: Set<string>,
 *     bands: Map<string, number|null>,  // best quality per band
 *     quality: number|null }            // best quality across all channels
 */
export function summarizeGateways(list) {
  const byKey = new Map();

  list.forEach((rms) => {
    if (rms.lat == null || rms.lon == null) {
      return;
    }
    const key = gatewayKey(rms);
    let gateway = byKey.get(key);
    if (!gateway) {
      gateway = {
        key,
        callsign: rms.callsign,
        lat: rms.lat,
        lon: rms.lon,
        channels: [],
        modes: new Set(),
        bands: new Map(),
        quality: null,
      };
      byKey.set(key, gateway);
    }

    gateway.channels.push(rms);
    gateway.modes.add(rms.modes);

    const quality = linkQuality(rms);
    if (rms.band) {
      const bandQuality = gateway.bands.get(rms.band);
      if (quality != null && (bandQuality == null || quality > bandQuality)) {
        gateway.bands.set(rms.band, quality);
      } else if (!gateway.bands.has(rms.band)) {
        gateway.bands.set(rms.band, null);
      }
    }
    if (quality != null && (gateway.quality == null || quality > gateway.quality)) {
      gateway.quality = quality;
    }
  });

  return byKey;
}

/** Bands of a gateway, best quality first (unpredicted bands last). */
export function bandSummary(gateway) {
  return Array.from(gateway.bands.entries())
    .map(([band, quality]) => ({ band, quality }))
    .sort((a, b) => {
      if (a.quality !== b.quality) {
        if (a.quality == null) return 1;
        if (b.quality == null) return -1;
        return b.quality - a.quality;
      }
      return a.band.localeCompare(b.band);
    });
}

// Predicted link quality is approximate, so channels within this many
// percentage points of the best count as near-ties and let the selected
// transport break the tie.
const QUALITY_TIE_TOLERANCE = 10;

/**
 * The channel to offer for a gateway: the best predicted link quality, but
 * preferring the selected transport when its channel is within
 * QUALITY_TIE_TOLERANCE of the best. Ties fall back to the selected transport,
 * then lowest frequency. All channels of a gateway share its position, so
 * distance does not help to rank them.
 *
 * Returns null when no channel has a connect URL.
 */
export function chooseChannel(gateway, preferredScheme) {
  const candidates = gateway.channels.filter((channel) => channelScheme(channel.url) != null);
  if (!candidates.length) {
    return null;
  }

  let bestQuality = null;
  candidates.forEach((channel) => {
    const quality = linkQuality(channel);
    if (quality != null && (bestQuality == null || quality > bestQuality)) {
      bestQuality = quality;
    }
  });

  const matchesPreferred = (channel) =>
    preferredScheme != null && channelScheme(channel.url) === preferredScheme;
  const isPreferred = (channel) => {
    if (!matchesPreferred(channel)) {
      return false;
    }
    if (bestQuality == null) {
      return true;
    }
    const quality = linkQuality(channel);
    return quality != null && bestQuality - quality <= QUALITY_TIE_TOLERANCE;
  };

  return candidates.slice().sort((a, b) => {
    const preferredA = isPreferred(a);
    const preferredB = isPreferred(b);
    if (preferredA !== preferredB) {
      return preferredA ? -1 : 1;
    }
    const qa = linkQuality(a);
    const qb = linkQuality(b);
    if (qa !== qb) {
      if (qa == null) return 1;
      if (qb == null) return -1;
      return qb - qa;
    }
    const matchA = matchesPreferred(a);
    const matchB = matchesPreferred(b);
    if (matchA !== matchB) {
      return matchA ? -1 : 1;
    }
    return frequency(a) - frequency(b);
  })[0];
}
