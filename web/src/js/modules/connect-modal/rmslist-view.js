import $ from 'jquery';
import { PredictionPopover } from './prediction-popover';
import { PredictionModal } from './prediction-modal';
import { MapView } from './map-view';
import {
  bestChannelFor,
  channelScheme,
  schemeModeFamilies,
  singleChannelScheme,
  transportScheme,
} from './gateways';

class RmslistView {
  constructor() {
    this.predictionPopover = new PredictionPopover();
    this.predictionModal = new PredictionModal();
    this.mapView = new MapView();
    this.rmslistData = [];
    this.filteredData = [];
    this.itemsShown = 0;
    this.itemsPerLoad = 100;
    this.hideLinkQuality = true;
    this.onRowClick = null;
    this.viewMode = 'list';
    this.singleScheme = null;
    this.modeFilter = '';
    this.modeFamilies = new Map();
  }

  init() {
    const $modal = $('#connectModal');
    const $container = $modal.find('#rmslist-container');
    const find = (selector) => $container.find(selector);

    this.$els = {
      container: $container,
      tbody: find('#rmslist tbody'),
      targetFilter: find('#targetFilterInput'),
      modeSearch: find('#modeSearchSelect'),
      bandSearch: find('#bandSearchSelect'),
      updateButton: find('#updateRmslistButton'),
      loadMoreButton: find('#loadmore-btn'),
      loadMore: find('#rmslist-loadmore'),
      spinner: find('#rmslistSpinner'),
      showingCount: find('#showing-count'),
      totalResults: find('#total-results'),
      qualityColumns: find('.link-quality-column'),
      showMapButton: $modal.find('#showMapButton'),
      showRmsListButton: $modal.find('#showRmsListButton'),
      transport: $modal.find('#transportSelect'),
    };

    this.mapView.onSelect = (channels) => this.onGatewaySelect(channels);
    this.mapView.onUseChannel = (channel) => this.onChannelUse(channel);
    this.mapView.useChannelFor = (gateway) =>
      bestChannelFor(gateway, this.offerSchemeFor(gateway));
    if (!this.mapView.init(this.$els.container)) {
      this.$els.showMapButton.hide();
    }

    this.$els.targetFilter.on('input', () => this.filterRmslist());
    this.$els.loadMoreButton.click(() => {
      this.loadMoreItems();
    });

    this.$els.showRmsListButton.click(() => {
      if (this.isExpanded() && this.viewMode === 'list') {
        this.$els.container.collapse('hide');
        return;
      }
      this.expandPanel();
      this.setView('list');
    });

    this.$els.showMapButton.click(() => {
      this.expandPanel();
      this.setView(this.viewMode === 'map' ? 'list' : 'map');
    });

    this.$els.updateButton.click((e) => {
      $(e.target).prop('disabled', true);
      this.updateRmslist(true);
    });

    this.$els.modeSearch.change(() => {
      this.updateRmslist();
    });

    this.$els.bandSearch.change(() => {
      this.updateRmslist();
    });

    this.$els.container.on('shown.bs.collapse', () => {
      this.updateViewButtons();
      this.updateRmslist();
      if (this.viewMode === 'map') {
        this.mapView.resize();
      }
    });

    this.$els.container.on('hidden.bs.collapse', () => {
      this.reset();
    });
  }

  currentScheme() {
    return transportScheme(this.$els.transport.val());
  }

  /**
   * The scheme to offer a channel for, or null when nothing can be offered
   * confidently.
   *
   * A specific mode filter already says which mode family the user wants, so
   * the transport match is enough. With "(any mode)" several experimental
   * services can share one transport, so the offer only stands when the
   * selected scheme maps to a single mode family in the current result set.
   */
  offerSchemeFor(gateway) {
    for (const scheme of [this.currentScheme(), this.singleScheme]) {
      if (!scheme || !this.hasScheme(gateway, scheme)) {
        continue;
      }
      if (this.modeFilter || this.familyCount(scheme) === 1) {
        return scheme;
      }
    }
    return null;
  }

  hasScheme(gateway, scheme) {
    return gateway.channels.some((channel) => channelScheme(channel.url) === scheme);
  }

  familyCount(scheme) {
    const families = this.modeFamilies.get(scheme);
    return families ? families.size : 0;
  }

  isExpanded() {
    return this.$els.container.hasClass('in');
  }

  expandPanel() {
    if (!this.isExpanded()) {
      this.$els.container.collapse('show');
    }
  }

  /** Active state mirrors what is visible: nothing while the panel is closed. */
  updateViewButtons() {
    const expanded = this.isExpanded();
    const isMap = this.viewMode === 'map';
    this.$els.showMapButton
      .toggleClass('active', expanded && isMap)
      .attr('aria-pressed', expanded && isMap ? 'true' : 'false');
    this.$els.showRmsListButton.toggleClass('active', expanded && !isMap);
  }

  setView(mode) {
    if (mode === 'map' && !this.mapView.show(this.filteredData, this.currentScheme())) {
      mode = 'list';
    }
    if (mode === 'list') {
      this.mapView.hide();
    }
    this.viewMode = mode;
    this.updateViewButtons();
  }

  onChannelUse(channel) {
    if (this.onRowClick) {
      this.onRowClick(channel.url);
    }
  }

  onGatewaySelect(channels) {
    // Invoked by the map popup's "Show N channels" button. The table has no
    // position column, so filtering can only narrow it to the callsign; rows
    // from that callsign's other sites are therefore included too.
    this.$els.targetFilter.val(channels[0].callsign);
    this.setView('list');
    this.filterRmslist();
  }

  reset() {
    this.$els.container.collapse('hide');
    this.mapView.reset();
    this.viewMode = 'list';
    this.updateViewButtons();
    this.rmslistData = [];
    this.filteredData = [];
    this.itemsShown = 0;
    this.$els.tbody.empty();
    this.$els.loadMore.hide();
    this.predictionModal.remove();
    this.predictionPopover.destroyAll();
  }

  onTransportChange(transport) {
    // Update rmslist view based on transport
    switch (transport) {
      case 'ardop':
      case 'pactor':
      case 'varafm':
      case 'varahf':
        this.$els.modeSearch.val(transport);
        break;
      case 'ax25':
      case 'ax25+linux':
      case 'ax25+agwpe':
      case 'ax25+serial-tnc':
        this.$els.modeSearch.val('packet');
        break;
      default:
        return;
    }
    this.$els.modeSearch.selectpicker('refresh');

    // Refresh the RMS list with the new filter
    this.updateRmslist();
  }

  updateRmslist(forceDownload) {
    let tbody = this.$els.tbody;

    this.predictionModal.remove();
    this.predictionPopover.destroyAll();

    let params = {
      mode: this.$els.modeSearch.val(),
      band: this.$els.bandSearch.val(),
      'force-download': forceDownload === true,
    };

    $.ajax({
      method: 'GET',
      url: '/api/rmslist',
      dataType: 'json',
      data: params,
      beforeSend: () => {
        tbody.empty();
        this.$els.spinner.show();
        this.$els.loadMore.hide();
      },
      success: (data) => {
        this.rmslistData = data;
        this.itemsShown = 0;
        this.filterRmslist();
      },
      complete: () => {
        this.$els.spinner.hide();
        this.$els.updateButton.prop('disabled', false);
      },
    });
  }

  filterRmslist() {
    const filterText = this.$els.targetFilter.val().toLowerCase();
    this.filteredData = this.rmslistData.filter(rms =>
      rms.callsign.toLowerCase().startsWith(filterText)
    );
    this.singleScheme = singleChannelScheme(this.filteredData);
    this.modeFilter = this.$els.modeSearch.val();
    this.modeFamilies = schemeModeFamilies(this.filteredData);
    this.itemsShown = Math.min(this.itemsPerLoad, this.filteredData.length);
    this.hideLinkQuality = this.filteredData.every(rms => rms.prediction == null);

    const initialData = this.filteredData.slice(0, this.itemsShown);
    this.renderRmslist(initialData, this.hideLinkQuality);
    this.updateLoadMoreControls();
    this.mapView.setData(this.filteredData, this.currentScheme());
  }

  loadMoreItems() {
    const currentItems = this.itemsShown;
    this.itemsShown = Math.min(this.itemsShown + this.itemsPerLoad, this.filteredData.length);
    const newItems = this.filteredData.slice(currentItems, this.itemsShown);
    this.appendToRmslist(newItems);
    this.updateLoadMoreControls();
  }

  updateLoadMoreControls() {
    this.$els.showingCount.text(this.itemsShown);
    this.$els.totalResults.text(this.filteredData.length);

    const hasMore = this.itemsShown < this.filteredData.length;
    this.$els.loadMoreButton.toggle(hasMore);
    this.$els.loadMore.toggle(this.filteredData.length > 0);
  }

  appendToRmslist(data) {
    this.renderRmslistRows(data, this.hideLinkQuality);
  }

  renderRmslist(data, hideLinkQuality) {
    let tbody = this.$els.tbody;
    tbody.empty();
    this.$els.qualityColumns.toggle(!hideLinkQuality);
    this.renderRmslistRows(data, hideLinkQuality);
  }

  renderRmslistRows(data, hideLinkQuality) {
    let tbody = this.$els.tbody;

    data.forEach((rms) => {
      let tr = $('<tr>')
        .append($('<td class="text-left">').text(rms.callsign))
        .append($('<td class="text-left">').text(rms.distance.toFixed(0) + ' km'))
        .append($('<td class="text-left">').text(rms.modes))
        .append($('<td class="text-right">').text(rms.dial.desc));

      let linkQualityCell = $('<td class="text-right link-quality-cell">');
      if (hideLinkQuality) {
        linkQualityCell.hide();
      } else {
        let linkQualityText = rms.prediction == null ? 'N/A' : rms.prediction.link_quality + '%';
        let span = $('<span>').text(linkQualityText);
        if (rms.prediction) {
          span.css('cursor', 'pointer').css('border-bottom', '1px dotted #337ab7');
          if (rms.prediction.output_values) {
            this.predictionPopover.attach(span, rms.prediction.output_values);
          }
          if (rms.prediction.output_raw) {
            span.on('click', (e) => {
              e.stopPropagation();
              e.preventDefault();
              this.predictionPopover.hide(span);
              this.predictionModal.show(rms.callsign, rms.prediction.output_raw);
              return false;
            });
          }
        }
        linkQualityCell.append(span);
      }
      tr.append(linkQualityCell);

      tr.click((e) => {
        tbody.find('.active').removeClass('active');
        tr.addClass('active');
        if (this.onRowClick) {
          this.onRowClick(rms.url);
        }
      });
      tbody.append(tr);
    });
  }
}

export { RmslistView };
