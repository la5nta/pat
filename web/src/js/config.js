import 'jquery';
import 'bootstrap/dist/js/bootstrap';
import 'bootstrap-select';
import 'bootstrap-tokenfield';
import { watchPosition } from './modules/position/index.js';

$(document).ready(function() {
  // Function to enforce minimum beacon interval
  function enforceMinBeaconInterval(input) {
    const value = parseInt(input.val(), 10);
    if (value > 0 && value < 10) {
      input.val(10);
    }
  }

  // Add blur handlers for beacon intervals
  $('#ardop_beacon_interval, #ax25_beacon_interval').on('blur', function() {
    enforceMinBeaconInterval($(this));
  });

  $('#mycall').on('blur', function() {
    var icon = $('#mycall-status');
    icon.empty();
    var callsign = $(this).val();
    if (callsign.length < 3) {
      icon.css('visibility', 'hidden');
      return;
    }
    icon.css('visibility', 'visible');
    icon.append($('<span>').addClass('glyphicon glyphicon-refresh icon-spin'));
    $.ajax({
      url: '/api/winlink-account/registration?callsign=' + callsign,
      type: 'GET',
      dataType: 'json',
      timeout: 10000,
      success: function(data) {
        icon.empty();
        if (data.exists) {
          icon.append($('<span>').addClass('glyphicon glyphicon-ok text-success').attr('title', 'Winlink account exists'));
          $('#create-account-prompt').hide();
        } else {
          icon.append($('<span>').addClass('glyphicon glyphicon-remove text-danger').attr('title', 'Winlink account does not exist'));
          $('#create-account-prompt').show();
        }
      },
      error: function() {
        icon.empty();
        icon.append($('<span>').addClass('glyphicon glyphicon-warning-sign text-warning').attr('title', 'Unable to verify Winlink account status'));
        $('#create-account-prompt').hide();
      }
    });
  });

  // Modal handling
  $('#create-account-link').click(function(e) {
    e.preventDefault();
    $('#modal-mycall').val($('#mycall').val());
    // Reset modal to step 1
    navigateToStep(1);
    $('.breadcrumb-step').removeClass('completed');
    $('#createAccountModal').modal('show');
  });

  function navigateToStep(step) {
    // Update breadcrumbs
    $('.breadcrumb-step').removeClass('active');
    $('.breadcrumb-step[data-step="' + step + '"]').addClass('active');

    for (let i = 1; i < step; i++) {
      $('.breadcrumb-step[data-step="' + i + '"]').addClass('completed');
    }
    for (let i = step; i <= 4; i++) {
      $('.breadcrumb-step[data-step="' + i + '"]').removeClass('completed');
    }


    // Show/hide panes
    $('.tab-pane').hide();
    $('#step' + step).show();
  }

  function validatePassword() {
    var password = $('#modal-password').val();
    var verifyPassword = $('#modal-password-verify').val();
    var passwordStatus = $('#password-status');
    var verifyStatus = $('#password-verify-status');
    var nextBtn = $('#next-step2');

    var isLengthValid = password.length >= 6 && password.length <= 12;
    var doPasswordsMatch = password === verifyPassword;

    // Length validation
    passwordStatus.empty();
    if (isLengthValid) {
      passwordStatus.append($('<span>').addClass('glyphicon glyphicon-ok text-success'));
    } else {
      passwordStatus.append($('<span>').addClass('glyphicon glyphicon-remove text-danger'));
    }

    // Match validation
    verifyStatus.empty();
    if (verifyPassword.length > 0) {
      if (doPasswordsMatch) {
        verifyStatus.append($('<span>').addClass('glyphicon glyphicon-ok text-success'));
      } else {
        verifyStatus.append($('<span>').addClass('glyphicon glyphicon-remove text-danger'));
      }
    }

    // Enable/disable next button
    if (isLengthValid && doPasswordsMatch) {
      nextBtn.prop('disabled', false);
    } else {
      nextBtn.prop('disabled', true);
    }
  }

  $('#modal-password, #modal-password-verify').on('input', validatePassword);
  $('#modal-email').on('input', function() {
    var email = $(this).val();
    var emailStatus = $('#email-status');
    var nextBtn = $('#next-step3');

    // Simple email regex
    var emailRegex = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

    emailStatus.empty();
    if (email.length === 0) {
      nextBtn.prop('disabled', false);
      return;
    }

    if (emailRegex.test(email)) {
      emailStatus.append($('<span>').addClass('glyphicon glyphicon-ok text-success'));
      nextBtn.prop('disabled', false);
    } else {
      emailStatus.append($('<span>').addClass('glyphicon glyphicon-remove text-danger'));
      nextBtn.prop('disabled', true);
    }
  });

  $('#next-step1').click(function() { navigateToStep(2); });
  $('#prev-step2').click(function() { navigateToStep(1); });
  $('#next-step2').click(function() { navigateToStep(3); });
  $('#prev-step3').click(function() { navigateToStep(2); });
  $('#next-step3').click(function() { navigateToStep(4); });
  $('#prev-step4').click(function() { navigateToStep(3); });

  $('#consent-checkbox').on('change', function() {
    $('#finish-creation').prop('disabled', !$(this).is(':checked'));
  });

  $('#finish-creation').click(function() {
    var callsign = $('#modal-mycall').val();
    var password = $('#modal-password').val();
    var email = $('#modal-email').val();

    var btn = $(this);
    btn.prop('disabled', true).html('<span class="glyphicon glyphicon-hourglass" style="margin-right: 5px;"></span> Creating...');

    $.ajax({
      url: '/api/winlink-account/registration',
      type: 'POST',
      contentType: 'application/json',
      data: JSON.stringify({
        callsign: callsign,
        password: password,
        password_recovery_email: email
      }),
      success: function() {
        btn.html('<span class="glyphicon glyphicon-ok" style="margin-right: 5px;"></span> Created');
        $('#createAccountModal').modal('hide');
        // Update icon to success since we just created it.
        var icon = $('#mycall-status');
        icon.empty();
        icon.append($('<span>').addClass('glyphicon glyphicon-ok text-success').attr('title', 'Winlink account created'));
        $('#secure_login_password').val(password);
        var prompt = $('#create-account-prompt');
        prompt.removeClass('alert-warning').addClass('alert-success').empty().append(
          $('<span>').text('Account ' + callsign + ' created.')
        ).show();
      },
      error: function(xhr) {
        btn.prop('disabled', false).html('Create Account');
        alert('Failed to create account: ' + (xhr.responseText || xhr.statusText).trim());
      }
    });
  });

  $('#toggle-password').click(function() {
    var passwordField = $('#secure_login_password');
    var passwordFieldType = passwordField.attr('type');
    var icon = $(this).find('span');

    if (passwordFieldType === 'password') {
      passwordField.attr('type', 'text');
      icon.removeClass('glyphicon-eye-open').addClass('glyphicon-eye-close');
    } else {
      passwordField.attr('type', 'password');
      icon.removeClass('glyphicon-eye-close').addClass('glyphicon-eye-open');
    }
  });

  $('#locate-me').click(function() {
    var button = $(this);
    var icon = button.find('span');
    var locatorField = $('#locator');
    var statusDiv = $('#locate-status');
    var watch = null;
    var failSafe = 0;

    // Change button state to indicate active location tracking
    button.prop('disabled', true);
    icon.removeClass('glyphicon-map-marker').addClass('glyphicon-refresh icon-spin');
    statusDiv.hide(); // Clear any previous status

    function status(classes, text) {
      statusDiv.removeClass('text-info text-success text-danger text-warning').addClass(classes).text(text).show();
    }

    // Function to stop watching and reset button
    function stopWatching() {
      if (watch) {
        watch.stop();
        watch = null;
      }
      if (failSafe) {
        clearTimeout(failSafe);
        failSafe = 0;
      }
      button.prop('disabled', false);
      icon.removeClass('glyphicon-refresh icon-spin').addClass('glyphicon-map-marker');
    }

    // Update the locator field from a position. The backend includes the grid
    // square for its own sources; browser fixes are converted here.
    function setLocator(locator, accuracy, source) {
      locatorField.val(locator);
      var sourceText = source === 'gpsd' ? 'GPS device' : 'geolocation';
      var accuracyText = accuracy ? ' (accuracy: ' + Math.round(accuracy) + 'm)' : '';
      status('text-success', 'Locator updated from ' + sourceText + accuracyText);
      console.log('Locator set to:', locator, 'from', sourceText, accuracyText);
      stopWatching();
    }

    // Function to convert coordinates to locator and update field
    function updateLocatorFromCoords(lat, lon, accuracy, source) {
      $.ajax({
        url: '/api/coords_to_locator',
        type: 'POST',
        contentType: 'application/json',
        data: JSON.stringify({ lat, lon }),
        success: function(response) {
          setLocator(response.locator, accuracy, source);
        },
        error: function(xhr) {
          status('text-danger', 'Failed to convert location to grid locator.');
          console.error('Failed to convert coordinates to locator:', xhr.responseText);
          stopWatching();
        }
      });
    }

    watch = watchPosition(
      function(position) {
        // The configured locator is the field we are setting here, so it must
        // not be used as the input for itself. It is only delivered when the
        // browser could not provide a position.
        if (position.source === 'config') {
          status('text-info', 'No GPS or browser position available.');
          stopWatching();
          return;
        }
        if (position.locator) {
          setLocator(position.locator, position.accuracy, position.source);
          return;
        }
        updateLocatorFromCoords(position.lat, position.lon, position.accuracy, position.source);
      },
      {
        maxAccuracy: 1000,
        onStatus: function(value, detail) {
          switch (value) {
            case 'requesting':
              status('text-info', 'Checking if GPS device is available...');
              break;
            case 'browser':
              status('text-info', 'Waiting for position from geolocation...');
              break;
            case 'accuracy':
              status('text-info', 'Waiting for better GPS accuracy... (current: ' + Math.round(detail) + 'm)');
              console.log('Waiting for better accuracy (current: ' + Math.round(detail) + 'm, need: ≤1000m)');
              break;
            case 'unsupported':
              status('text-danger', 'Geolocation is not supported by this browser.');
              stopWatching();
              break;
            case 'error':
              status('text-danger', 'Location unavailable. Please allow location access and try again.');
              stopWatching();
              break;
            default:
              break;
          }
        },
      }
    );

    // Fail-safe: stop watching after 60 seconds
    failSafe = setTimeout(function() {
      failSafe = 0;
      if (watch) {
        status('text-warning', 'Location request timed out. Please try again.');
        console.log('Timeout reached, stopping location watch');
        stopWatching();
      }
    }, 60000);
  });

  // Initialize Bootstrap Select components and tokenfield
  $('#ardop_arq_bandwidth, #mercury_bandwidth, #vara_hf_bandwidth').selectpicker();
  const tokenfieldConfig = {
    delimiter: [',', ';', ' '],
    createTokensOnBlur: true,
  };
  $('#auxiliary_addresses').tokenfield(tokenfieldConfig);
  // Load current config
  let originalConfig;

  function loadConfig() {
    $.ajax({
      url: '/api/config',
      type: 'GET',
      dataType: 'json',
      success: function(config) {
        originalConfig = JSON.parse(JSON.stringify(config)); // Deep clone
      $('#mycall').val(config.mycall).trigger('blur');
      $('#locator').val(config.locator);
      $('#auto_download_limit').val(typeof config.auto_download_size_limit === 'number' ? config.auto_download_size_limit : -1);
      $('#secure_login_password').val(config.secure_login_password ? '[REDACTED]' : '')
        .on('focus', function() {
          if (originalConfig.secure_login_password && $(this).val() === '[REDACTED]') {
            $(this).val('');
          }
        })
        .on('blur', function() {
          if (originalConfig.secure_login_password && $(this).val() === '') {
            $(this).val('[REDACTED]');
          }
        });

      // Populate auxiliary addresses as direct strings
      const auxAddrs = (config.auxiliary_addresses || [])
        .filter(addr => addr && addr.trim()) // Filter empty/whitespace strings
        .map(addr => ({ value: addr, label: addr }));
      $('#auxiliary_addresses').tokenfield('setTokens', auxAddrs);

      // Populate Hamlib rigs
      const rigs = config.hamlib_rigs || {};
      const rigsContainer = $('#rigsContainer');
      const rigTemplate = $('.rig-row').first().clone();
      rigsContainer.empty();

      Object.entries(rigs).forEach(([name, rig]) => {
        const row = rigTemplate.clone();
        const nameInput = row.find('.rig-name').val(name);
        nameInput.on('input', updateRigSelects); // Add input listener
        row.find('.rig-network').val(rig.network || '');
        row.find('.rig-address').val(rig.address || '');
        row.find('.rig-vfo').val(rig.VFO);
        rigsContainer.append(row);
      });

      if (Object.keys(rigs).length === 0) {
        rigsContainer.append(rigTemplate.clone());
      }

      updateRigSelects(); // Refresh rig dropdowns with loaded data

      // Populate transport configs
      $('#ardop_addr').val(config.ardop.addr);
      // Convert bandwidth object to string format
      $('#ardop_connect_requests').val(config.ardop.connect_requests);
      const arqBW = config.ardop.arq_bandwidth;
      const bwValue = arqBW ? `${arqBW.Max}${arqBW.Forced ? 'FORCED' : 'MAX'}` : '';
      $('#ardop_arq_bandwidth').val(bwValue).selectpicker('refresh');
      $('#ardop_cwid_enabled').prop('checked', config.ardop.cwid_enabled);
      $('#ardop_beacon_interval').val(config.ardop.beacon_interval);
      $('#pactor_path').val(config.pactor.path);
      $('#pactor_baudrate').val(config.pactor.baudrate);
      $('#pactor_init_script').val(config.pactor.custom_init_script);
      // Initialize all pactor engine configs as collapsed first,
      // then show the selected one
      $('.pactor-engine-config .panel-collapse').collapse('hide');
      $('#pactor_engine').val(config.pactor.engine).trigger('change');
      $('#pactor_ptb_addr').val(config.pactor_ptb.addr);
      $('#mercury_addr').val(config.mercury.addr);
      $('#mercury_bandwidth').val(config.mercury.bandwidth || '').selectpicker('refresh');
      $('#vara_hf_addr').val(config.varahf.addr);
      $('#vara_hf_bandwidth').val(config.varahf.bandwidth || '').selectpicker('refresh');
      $('#vara_fm_addr').val(config.varafm.addr);
      $('#ratchet_addr').val(config.ratchet.addr);

      // Populate transport rig selections
      $('#ardop_rig').val(config.ardop.rig);
      $('#ardop_ptt_ctrl').prop('checked', config.ardop.ptt_ctrl);
      $('#ax25_rig').val(config.ax25.rig);
      $('#pactor_rig').val(config.pactor.rig);
      $('#mercury_rig').val(config.mercury.rig);
      $('#mercury_ptt_ctrl').prop('checked', config.mercury.ptt_ctrl);
      $('#vara_hf_rig').val(config.varahf.rig);
      $('#vara_hf_ptt_ctrl').prop('checked', config.varahf.ptt_ctrl);
      $('#vara_fm_rig').val(config.varafm.rig);
      $('#vara_fm_ptt_ctrl').prop('checked', config.varafm.ptt_ctrl);
      $('#ratchet_rig').val(config.ratchet.rig);

      // Populate telnet config
      $('#telnet_listen_addr').val(config.telnet.listen_addr);
      $('#telnet_password').val(config.telnet.password);

      // Populate AX25 config
      const ax25Config = config.ax25;
      // Initialize all engine configs as collapsed first
      $('.ax25-engine-config .panel-collapse').collapse('hide');
      // Then show the selected one
      $('#ax25_engine').val(ax25Config.engine).trigger('change');
      $('#ax25_linux_port').val(config.ax25_linux.port);
      $('#agwpe_addr').val(config.agwpe.addr);
      $('#agwpe_radio_port').val(config.agwpe.radio_port);
      $('#serial_tnc_path').val(config['serial-tnc'].path);
      $('#serial_tnc_baud').val(config['serial-tnc'].serial_baud);
      $('#serial_tnc_type').val(config['serial-tnc'].type);
      $('#serial_tnc_hbaud').val(config['serial-tnc'].hbaud);
      $('#ax25_kiss_device').val(config.ax25_kiss.device);
      $('#ax25_kiss_baud').val(config.ax25_kiss.baud);
      $('#ax25_kiss_init').val(config.ax25_kiss.init);
      $('#ax25_kiss_scs_packet_baud').val(config.ax25_kiss.scs_packet_baud);
      $('#ax25_kiss_scs_packet_port').val(config.ax25_kiss.scs_packet_port);
      $('#ax25_kiss_port').val(config.ax25_kiss.port);
      $('#ax25_kiss_radio_baud').val(config.ax25_kiss.radio_baud);
      $('#ax25_kiss_txdelay').val(config.ax25_kiss.txdelay);
      $('#ax25_kiss_persist').val(config.ax25_kiss.persist);
      $('#ax25_kiss_slottime').val(config.ax25_kiss.slottime);
      $('#ax25_kiss_txtail').val(config.ax25_kiss.txtail);
      $('#ax25_kiss_full_duplex').prop('checked', config.ax25_kiss.full_duplex);
      $('#ax25_kiss_maxframe').val(config.ax25_kiss.maxframe);
      $('#ax25_kiss_params').val(config.ax25_kiss.params);
      $('#ax25_kiss_monitor').prop('checked', config.ax25_kiss.monitor);
      $('#ax25_beacon_interval').val(config.ax25.beacon.every);
      $('#ax25_beacon_message').val(config.ax25.beacon.message);
      $('#ax25_beacon_dest').val(config.ax25.beacon.destination);

      // Populate GPSd config
      $('#gpsd_enable_http').prop('checked', config.gpsd.enable_http);
      $('#gpsd_allow_forms').prop('checked', config.gpsd.allow_forms);
      $('#gpsd_use_server_time').prop('checked', config.gpsd.use_server_time);
      $('#gpsd_update_locator').prop('checked', config.gpsd.update_locator);
      $('#gpsd_addr').val(config.gpsd.addr);

      // Set listen methods checkboxes
      const listenMethods = config.listen || [];
      $('input[name="listen_methods[]"]').each(function() {
        $(this).prop('checked', listenMethods.includes($(this).val()));
      });

      // Populate connect aliases
      const aliases = config.connect_aliases || {};
      const container = $('#aliasesContainer');
      const templateRow = $('.alias-row').first().clone(); // Cache template before emptying
      templateRow.find('input').val(''); // Clear any values from bfcache
      container.empty();
      Object.entries(aliases).forEach(([key, value]) => {
        const row = templateRow.clone();
        row.find('.alias-key').val(key);
        row.find('.alias-value').val(value);
        container.append(row);
      });
      // Always add at least one empty row
      if (Object.keys(aliases).length === 0) {
        container.append(templateRow.clone());
      }

      // Populate schedules
      const schedules = config.schedule || {};
      const scheduleContainer = $('#scheduleContainer');
      const scheduleTemplateRow = $('.schedule-row').first().clone();
      scheduleTemplateRow.find('input').val(''); // Clear any values from bfcache
      scheduleContainer.empty();
      Object.entries(schedules).forEach(([expr, cmd]) => {
        const row = scheduleTemplateRow.clone();
        row.find('.schedule-expr').val(expr);
        row.find('.schedule-cmd').val(cmd);
        scheduleContainer.append(row);
      });
      // Always add at least one empty row
      if (Object.keys(schedules).length === 0) {
        scheduleContainer.append(scheduleTemplateRow.clone());
      }

      // Handle create-account action from query parameter
      const urlParams = new URLSearchParams(window.location.search);
      if (urlParams.get('action') === 'create-account') {
        $('#create-account-link').click();
      }
    }, error: function(xhr) {
      showError('Failed to load config: ' + xhr.responseText);
    }
    });
  }

  // Load config on initial page load
  loadConfig();

  // Detect bfcache restoration and reload config
  $(window).on('pageshow', function(event) {
    if (event.originalEvent.persisted) {
      // Page was restored from bfcache, reload the config
      loadConfig();
    }
  });

  // Handle form submission
  $('#configForm').submit(function(e) {
    e.preventDefault();

    // Create working copy from original
    const updatedConfig = JSON.parse(JSON.stringify(originalConfig));

    // Update listen methods from checkboxes. Methods without a checkbox
    // (e.g. transport schemes added outside this page) are retained.
    const checkboxListenMethods = $('input[name="listen_methods[]"]').map(function() {
      return $(this).val();
    }).get();
    const selectedListenMethods = $('input[name="listen_methods[]"]:checked').map(function() {
      return $(this).val();
    }).get();
    const unknownListenMethods = (originalConfig.listen || []).filter(
      method => !checkboxListenMethods.includes(method)
    );
    updatedConfig.listen = [...new Set([...selectedListenMethods, ...unknownListenMethods])];

    // Update GUI-managed fields
    updatedConfig.mycall = $('#mycall').val();
    updatedConfig.locator = $('#locator').val();
    updatedConfig.secure_login_password = $('#secure_login_password').val() || originalConfig.secure_login_password;
    updatedConfig.auto_download_size_limit = $('#auto_download_limit').val() === '' ? -1 : parseInt($('#auto_download_limit').val());

    // Auxiliary Addresses - store as direct strings
    updatedConfig.auxiliary_addresses = $('#auxiliary_addresses').tokenfield('getTokens')
      .filter(t => t.value.trim()) // Filter out empty tokens
      .map(token => token.value); // Store the full string value

    // Update transport configs with spread operators
    updatedConfig.ardop = {
      ...originalConfig.ardop,
      addr: $('#ardop_addr').val(),
      connect_requests: parseInt($('#ardop_connect_requests').val(), 10) || undefined,
      arq_bandwidth: (() => {
        const val = $('#ardop_arq_bandwidth').val();
        if (!val) return {};
        const match = val.match(/(\d+)(MAX|FORCED)/);
        return match ? {
          Max: parseInt(match[1], 10),
          Forced: match[2] === 'FORCED'
        } : {};
      })(),
      cwid_enabled: $('#ardop_cwid_enabled').is(':checked'),
      rig: $('#ardop_rig').val(),
      ptt_ctrl: $('#ardop_ptt_ctrl').is(':checked'),
      beacon_interval: parseInt($('#ardop_beacon_interval').val(), 10)
    };
    // Merge pactor config with existing values
    updatedConfig.pactor = {
      ...originalConfig.pactor,
      engine: $('#pactor_engine').val(),
      path: $('#pactor_path').val(),
      baudrate: parseInt($('#pactor_baudrate').val(), 10),
      custom_init_script: $('#pactor_init_script').val(),
      rig: $('#pactor_rig').val()
    };
    // Merge pactor_ptb config with existing values
    updatedConfig.pactor_ptb = {
      ...originalConfig.pactor_ptb,
      addr: $('#pactor_ptb_addr').val()
    };
    // Merge mercury config with existing values
    updatedConfig.mercury = {
      ...originalConfig.mercury,
      addr: $('#mercury_addr').val(),
      bandwidth: parseInt($('#mercury_bandwidth').val(), 10) || 0, // 0 = default
      rig: $('#mercury_rig').val(),
      ptt_ctrl: $('#mercury_ptt_ctrl').is(':checked')
    };
    // Merge varahf config with existing values
    updatedConfig.varahf = {
      ...originalConfig.varahf,
      addr: $('#vara_hf_addr').val(),
      bandwidth: parseInt($('#vara_hf_bandwidth').val(), 10),
      rig: $('#vara_hf_rig').val(),
      ptt_ctrl: $('#vara_hf_ptt_ctrl').is(':checked')
    };
    // Merge varafm config with existing values
    updatedConfig.varafm = {
      ...originalConfig.varafm,
      addr: $('#vara_fm_addr').val(),
      rig: $('#vara_fm_rig').val(),
      ptt_ctrl: $('#vara_fm_ptt_ctrl').is(':checked')
    };
    // Merge ratchet config with existing values
    updatedConfig.ratchet = {
      ...originalConfig.ratchet,
      addr: $('#ratchet_addr').val(),
      rig: $('#ratchet_rig').val()
    };
    // Merge telnet config with existing values
    updatedConfig.telnet = {
      ...originalConfig.telnet,
      listen_addr: $('#telnet_listen_addr').val(),
      password: $('#telnet_password').val()
    };
    updatedConfig.ax25 = {
      ...originalConfig.ax25,
      engine: $('#ax25_engine').val(),
      rig: $('#ax25_rig').val(),
      beacon: {
        ...(originalConfig.ax25 && originalConfig.ax25.beacon) || {}, // Preserve existing beacon fields
        every: parseInt($('#ax25_beacon_interval').val(), 10),
        message: $('#ax25_beacon_message').val(),
        destination: $('#ax25_beacon_dest').val()
      }
    };
    // Merge ax25_linux config with existing values
    updatedConfig.ax25_linux = {
      ...originalConfig.ax25_linux,
      port: $('#ax25_linux_port').val()
    };
    // Merge agwpe config with existing values
    updatedConfig.agwpe = {
      ...originalConfig.agwpe,
      addr: $('#agwpe_addr').val(),
      radio_port: parseInt($('#agwpe_radio_port').val(), 10)
    };
    // Merge serial-tnc config with existing values
    updatedConfig['serial-tnc'] = {
      ...originalConfig['serial-tnc'],
      path: $('#serial_tnc_path').val(),
      serial_baud: parseInt($('#serial_tnc_baud').val(), 10),
      type: $('#serial_tnc_type').val(),
      hbaud: parseInt($('#serial_tnc_hbaud').val(), 10)
    };
    // Merge ax25_kiss config with existing values
    updatedConfig.ax25_kiss = {
      ...originalConfig.ax25_kiss,
      device: $('#ax25_kiss_device').val(),
      baud: parseInt($('#ax25_kiss_baud').val(), 10) || 0,
      init: $('#ax25_kiss_init').val(),
      scs_packet_baud: parseInt($('#ax25_kiss_scs_packet_baud').val(), 10) || 0,
      scs_packet_port: parseInt($('#ax25_kiss_scs_packet_port').val(), 10) || 0,
      port: parseInt($('#ax25_kiss_port').val(), 10) || 0,
      radio_baud: parseInt($('#ax25_kiss_radio_baud').val(), 10) || 0,
      txdelay: parseInt($('#ax25_kiss_txdelay').val(), 10) || 0,
      persist: parseInt($('#ax25_kiss_persist').val(), 10) || 0,
      slottime: parseInt($('#ax25_kiss_slottime').val(), 10) || 0,
      txtail: parseInt($('#ax25_kiss_txtail').val(), 10) || 0,
      full_duplex: $('#ax25_kiss_full_duplex').is(':checked'),
      maxframe: parseInt($('#ax25_kiss_maxframe').val(), 10) || 0,
      params: $('#ax25_kiss_params').val(),
      monitor: $('#ax25_kiss_monitor').is(':checked')
    };
    updatedConfig.gpsd = {
      ...originalConfig.gpsd,
      // Note: enable_http is excluded from web updates for security reasons
      allow_forms: $('#gpsd_allow_forms').is(':checked'),
      use_server_time: $('#gpsd_use_server_time').is(':checked'),
      update_locator: $('#gpsd_update_locator').is(':checked'),
      addr: $('#gpsd_addr').val()
    };


    // Handle collection fields (complete replacement)
    updatedConfig.hamlib_rigs = {};
    $('.rig-row').each(function() {
      const name = $(this).find('.rig-name').val();
      const network = $(this).find('.rig-network').val();
      const address = $(this).find('.rig-address').val();

      if (name && address) {
        updatedConfig.hamlib_rigs[name] = {
          address: address,
          network: network,
          VFO: $(this).find('.rig-vfo').val()
        };
      }
    });

    updatedConfig.connect_aliases = {};
    $('.alias-row').each(function() {
      const key = $(this).find('.alias-key').val();
      const value = $(this).find('.alias-value').val();
      if (key && value) {
        updatedConfig.connect_aliases[key] = value;
      }
    });

    updatedConfig.schedule = {};
    $('.schedule-row').each(function() {
      const expr = $(this).find('.schedule-expr').val();
      const cmd = $(this).find('.schedule-cmd').val();
      if (expr && cmd) {
        updatedConfig.schedule[expr] = cmd;
      }
    });

    $.ajax({
      url: '/api/config',
      type: 'PUT',
      contentType: 'application/json',
      data: JSON.stringify(updatedConfig),
      success: function() {
        originalConfig = JSON.parse(JSON.stringify(updatedConfig)); // Update base config
        showSuccess('Configuration saved successfully');
        $('#restartNotice').modal('show');
        // Reset restart status when showing the modal
        $('#restartStatus').hide().empty();
        $('#restartNow').prop('disabled', false).html('<span class="glyphicon glyphicon-refresh" style="margin-right: 5px;"></span> Restart Now');
      },
      error: function(xhr) {
        showError('Save failed: ' + (xhr.responseText || xhr.statusText).trim());
      }
    });
  });

  $('#restartNow').click(function() {
    const btn = $(this);
    const statusDiv = $('#restartStatus');

    btn.prop('disabled', true).html('<span class="glyphicon glyphicon-hourglass" style="margin-right: 5px;"></span> Restarting...');
    statusDiv.hide().empty();

    $.ajax({
      url: '/api/reload',
      type: 'POST',
      success: function() {
        setTimeout(function() {
          let attempts = 0;
          const maxAttempts = 30; // 3 seconds
          const interval = setInterval(function() {
            $.ajax({
              url: '/api/status',
              type: 'GET',
              success: function() {
                clearInterval(interval);
                btn.html('<span class="glyphicon glyphicon-ok" style="margin-right: 5px;"></span> Restarted');
                statusDiv.removeClass('alert-danger').addClass('alert alert-success').text('Restart successful!').show();
              },
              error: function() {
                attempts++;
                if (attempts >= maxAttempts) {
                  clearInterval(interval);
                  btn.prop('disabled', false).html('<span class="glyphicon glyphicon-refresh" style="margin-right: 5px;"></span> Restart Now');
                  statusDiv.removeClass('alert-success').addClass('alert alert-danger').text('Restart timed out. Please check the application logs.').show();
                }
              }
            });
          }, 100);
        }, 1000); // Wait 1s before starting to poll
      },
      error: function(xhr) {
        btn.prop('disabled', false).html('<span class="glyphicon glyphicon-refresh" style="margin-right: 5px;"></span> Restart Now');
        statusDiv.removeClass('alert-success').addClass('alert alert-danger').text('Restart failed: ' + xhr.responseText).show();
      }
    });
  });

  function showSuccess(msg) {
    $('#statusMessage').removeClass('text-danger').addClass('text-success').text(msg);
  }

  function showError(msg) {
    $('#statusMessage').removeClass('text-success').addClass('text-danger').text(msg);
  }

  // Handle alias add/delete
  // Handle AX25 engine change
  $('#ax25_engine').on('change', function() {
    const selectedEngine = $(this).val();
    // Hide all engine configs first
    $('.ax25-engine-config').each(function() {
      const configDiv = $(this).find('.panel-collapse');
      if ($(this).data('engine') === selectedEngine) {
        configDiv.collapse('show');
      } else {
        configDiv.collapse('hide');
      }
    });
  }).trigger('change');

  // Handle PACTOR engine change
  $('#pactor_engine').on('change', function() {
    const selectedEngine = $(this).val();
    // Hide all engine configs first
    $('.pactor-engine-config').each(function() {
      const configDiv = $(this).find('.panel-collapse');
      if ($(this).data('engine') === selectedEngine) {
        configDiv.collapse('show');
      } else {
        configDiv.collapse('hide');
      }
    });
  }).trigger('change');

  // Handle rig add/delete
  $('#rigsContainer').on('click', '.delete-rig', function() {
    $(this).closest('.rig-row').remove();
  });

  function updateRigSelects() {
    const rigNames = [];
    $('.rig-row .rig-name').each(function() {
      const name = $(this).val();
      if (name) rigNames.push(name);
    });

    $('.rig-select').each(function() {
      const currentVal = $(this).val();
      $(this).empty().append($('<option>').val('').text('None'));
      rigNames.forEach(name => {
        $(this).append($('<option>').val(name).text(name));
      });
      $(this).val(currentVal);
    });
  }

  $('#addRig').click(function() {
    const newRow = $('.rig-row').first().clone();
    newRow.find('input').val('');
    newRow.find('.rig-address').val('127.0.0.1:4532');
    newRow.find('.rig-network').val('tcp');
    newRow.find('.rig-vfo').val('');
    newRow.find('.rig-name').on('input', updateRigSelects); // Add input listener
    $('#rigsContainer').append(newRow);
    updateRigSelects(); // Refresh selects after adding
  });

  $('#aliasesContainer').on('click', '.delete-alias', function() {
    $(this).closest('.alias-row').remove();
  });

  $('#addAlias').click(function() {
    const newRow = $('.alias-row').first().clone();
    newRow.find('input').val('');
    $('#aliasesContainer').append(newRow);
  });

  $('#scheduleContainer').on('click', '.delete-schedule', function() {
    $(this).closest('.schedule-row').remove();
  });

  $('#addSchedule').click(function() {
    const newRow = $('.schedule-row').first().clone();
    newRow.find('input').val('');
    $('#scheduleContainer').append(newRow);
  });
});
