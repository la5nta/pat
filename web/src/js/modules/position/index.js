import $ from 'jquery';

// By default all browser fixes are accepted, including coarse Wi-Fi/IP
// positions. Consumers that need a precise fix can pass maxAccuracy.
const DEFAULT_MAX_ACCURACY = Infinity; // meters

function normalize(res) {
  return {
    lat: res.lat,
    lon: res.lon,
    source: res.source,
    accuracy: res.accuracy,
    time: res.time,
    locator: res.locator,
  };
}

// Safari reports the Geolocation timestamp in seconds since 2001 instead of
// milliseconds since the Unix epoch (radar 9246279, issue #462). Use browser
// time there rather than trusting a value we cannot interpret. Elsewhere, fall
// back to now only when the timestamp is missing or invalid.
function isSafari() {
  return /^((?!chrome|android).)*safari/i.test(navigator.userAgent);
}

function fixTime(timestamp) {
  const ms = Number(timestamp);
  const usable = !isSafari() && Number.isFinite(ms) && ms > 0;
  return new Date(usable ? ms : Date.now()).toISOString();
}

function browserFix(pos) {
  return {
    lat: pos.coords.latitude,
    lon: pos.coords.longitude,
    accuracy: pos.coords.accuracy,
    source: 'frontend',
    time: fixTime(pos.timestamp),
  };
}

/**
 * Watch the station position.
 *
 * The backend is asked once: it returns GPSd when GPSd has a fix, otherwise
 * the configured locator. Since the backend does not stream updates,
 * a GPSd position is a single sample. When GPSd is unavailable the browser is
 * watched instead, and the configured locator is used only if the browser
 * cannot provide a position at all.
 *
 * When maxAccuracy is set, fixes worse than it are dropped and reported
 * through onStatus('accuracy', accuracy); an unknown accuracy is always
 * accepted.
 *
 * Positions from the backend carry their Maidenhead grid square in `locator`.
 * Browser fixes leave it undefined, since the conversion belongs to the
 * consumer that needs it.
 *
 * Returns a handle with stop().
 */
export function watchPosition(onPosition, { onStatus, maxAccuracy = DEFAULT_MAX_ACCURACY } = {}) {
  let stopped = false;
  let watchId = 0;
  let fallback = null;
  let hasBrowserFix = false;

  const status = (value, detail) => {
    if (!stopped && onStatus) {
      onStatus(value, detail);
    }
  };

  const deliver = (position) => {
    if (!stopped) {
      onPosition(position);
    }
  };

  const stopBrowser = () => {
    if (navigator.geolocation && watchId !== 0) {
      navigator.geolocation.clearWatch(watchId);
    }
    watchId = 0;
  };

  const stop = () => {
    stopped = true;
    stopBrowser();
  };

  const deliverFallback = () => {
    if (!fallback) {
      return;
    }
    const position = fallback;
    fallback = null;
    deliver(normalize(position));
  };

  const browserFailed = () => {
    stopBrowser();
    // A fix may already have been delivered; a later transient error must not
    // replace it with the less precise locator position.
    if (hasBrowserFix) {
      return;
    }
    if (fallback) {
      deliverFallback();
    } else {
      status('error');
    }
  };

  const onBrowserFix = (pos) => {
    const fix = browserFix(pos);
    if (fix.accuracy != null && fix.accuracy > maxAccuracy) {
      status('accuracy', fix.accuracy);
      return;
    }
    hasBrowserFix = true;
    deliver(fix);
  };

  const startBrowser = () => {
    if (stopped) {
      return;
    }
    if (!navigator.geolocation) {
      if (fallback) {
        deliverFallback();
      } else {
        status('unsupported');
      }
      return;
    }
    status('browser');
    watchId = navigator.geolocation.watchPosition(onBrowserFix, browserFailed, {
      enableHighAccuracy: true,
      maximumAge: 0,
    });
  };

  status('requesting');
  $.getJSON('/api/position')
    .done((res) => {
      if (stopped) {
        return;
      }
      if (res.source === 'gpsd') {
        deliver(normalize(res));
        return;
      }
      if (res.source === 'config') {
        fallback = res;
      }
      startBrowser();
    })
    .fail(startBrowser);

  return { stop };
}
