import $ from 'jquery';
import { alert, dateFormat, isInsecureOrigin } from '../utils/index.js';
import { watchPosition } from '../position/index.js';

export class Geolocation {
  constructor(statusPopover) {
    this.statusPopover = statusPopover;
    this.$container = $('#posModal');
    this.watch = null;
    // Set when the user picks a position themselves; stops the position source
    // from overwriting it. Cleared every time the modal is opened.
    this.manualOverride = false;
  }

  init() {
    if (!this.$container.length) {
      console.error('Geolocation module: Container not found');
      return;
    }

    this.$container.find('#pos_btn').click(() => {
      this.postPosition();
    });

    this.$container.find('#pos_lat, #pos_long').on('input', () => this.onManualPosition());

    this.$container.on('shown.bs.modal', () => {
      this.onModalShown();
    });

    this.$container.on('hidden.bs.modal', () => {
      this.onModalHidden();
    });
  }

  onModalShown() {
    this.manualOverride = false;
    this.startWatch();
  }

  onModalHidden() {
    this.stopWatch();
  }

  startWatch() {
    this.stopWatch();
    this.watch = watchPosition((position) => this.applyPosition(position), {
      onStatus: (status, detail) => this.showStatus(status, detail),
    });
  }

  stopWatch() {
    if (this.watch) {
      this.watch.stop();
      this.watch = null;
    }
  }

  applyPosition(position) {
    if (this.manualOverride) {
      return;
    }
    this.$container.find('#pos_lat').val(position.lat);
    this.$container.find('#pos_long').val(position.lon);
    this.$container
      .find('#pos_ts')
      .val(position.time ? new Date(position.time).getTime() : Date.now());

    const updated = position.time
      ? ' Last position update ' + dateFormat(new Date(position.time))
      : '';
    if (position.source === 'gpsd') {
      this.setStatus('Position received from GPS device.' + updated);
    } else if (position.source === 'frontend') {
      this.setStatus('Position received from browser geolocation.' + updated);
    } else {
      this.setStatus('No GPS available, using the configured locator position.');
    }
  }

  showStatus(status, detail) {
    switch (status) {
      case 'requesting':
        this.setStatus('Checking if GPS device is available');
        break;
      case 'browser':
        this.setStatus('Waiting for position (geolocation)...');
        break;
      case 'accuracy':
        this.setStatus('Waiting for better GPS accuracy... (current: ' + Math.round(detail) + 'm)');
        break;
      case 'unsupported':
        this.setStatus('Geolocation is not supported by this browser.');
        break;
      case 'error':
        this.setStatus('Geolocation unavailable.');
        if (isInsecureOrigin()) {
          this.statusPopover.displayInsecureOriginWarning('geolocation');
        }
        break;
      default:
        break;
    }
  }

  setStatus(text) {
    this.$container.find('#pos_status').text(text);
  }

  postPosition() {
    const pos = {
      lat: parseFloat(this.$container.find('#pos_lat').val()),
      lon: parseFloat(this.$container.find('#pos_long').val()),
      comment: this.$container.find('#pos_comment').val(),
      date: new Date(parseInt(this.$container.find('#pos_ts').val())),
    };

    $.ajax('/api/posreport', {
      data: JSON.stringify(pos),
      contentType: 'application/json',
      type: 'POST',
      success: (resp) => {
        this.$container.modal('toggle');
        alert(resp);
      },
      error: (xhr, st, resp) => {
        alert(resp + ': ' + xhr.responseText);
      },
    });
  }

  /**
   * The user picked a position themselves (typed it or, once the map exists,
   * dragged the marker). Stop the position source from overwriting it, and
   * stamp the report so it posts with a valid date.
   */
  onManualPosition() {
    if (!this.manualOverride) {
      this.manualOverride = true;
      this.stopWatch();
    }
    this.$container.find('#pos_ts').val(Date.now());
    this.setStatus('Position set manually.');
  }
}
