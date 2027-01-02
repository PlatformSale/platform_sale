(function () {
  'use strict';

  var script = document.currentScript;
  var specURL = script ? script.getAttribute('data-spec-url') : '/openapi/v1/openapi.json';
  var interactive = script ? script.getAttribute('data-interactive') === 'true' : false;

  function showMessage(id, text, background, border) {
    var existing = document.getElementById(id);
    if (existing) {
      existing.parentNode.removeChild(existing);
    }
    var element = document.createElement('div');
    element.id = id;
    element.setAttribute('role', 'alert');
    element.style.margin = '16px';
    element.style.padding = '12px 16px';
    element.style.border = '1px solid ' + border;
    element.style.background = background;
    element.style.color = '#1f2328';
    element.style.fontFamily = 'sans-serif';
    element.textContent = text;

    var ui = document.getElementById('swagger-ui');
    if (ui && ui.parentNode) {
      ui.parentNode.insertBefore(element, ui);
    } else {
      document.body.appendChild(element);
    }
  }

  function showError(message) {
    showMessage('openapi-error', message, '#fff5f5', '#f5c2c7');
  }

  function showWarning() {
    showMessage(
      'openapi-live-key-warning',
      'Try it out uses real ps_live_* API keys. Use dedicated keys: customers:read for reads, customers:write for creating or updating customers, with a short expiry.',
      '#fff8e1',
      '#f0c36d'
    );
  }

  fetch(specURL, {
    credentials: 'same-origin',
    headers: { Accept: 'application/json' }
  })
    .then(function (response) {
      if (!response.ok) {
        throw new Error('Failed to load OpenAPI specification (' + response.status + ')');
      }
      return response.json();
    })
    .then(function (spec) {
      if (interactive) {
        spec.servers = [{ url: window.location.origin + '/api/external/v1' }];
        showWarning();
      }

      if (!window.SwaggerUIBundle) {
        throw new Error('Swagger UI bundle is not loaded');
      }

      window.ui = window.SwaggerUIBundle({
        spec: spec,
        dom_id: '#swagger-ui',
        deepLinking: true,
        persistAuthorization: false,
        validatorUrl: null,
        supportedSubmitMethods: interactive
          ? ['get', 'put', 'post', 'delete', 'options', 'head', 'patch', 'trace']
          : [],
        presets: [window.SwaggerUIBundle.presets.apis, window.SwaggerUIStandalonePreset],
        layout: 'StandaloneLayout'
      });
    })
    .catch(function (error) {
      showError(error && error.message ? error.message : 'Failed to load API documentation');
    });
})();
