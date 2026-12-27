/*
 * Runs in the page of an H5P activity, before the H5P core.
 *
 * The page is framed with sandbox="allow-scripts allow-forms": it has an origin
 * of its own that nothing shares, so it can neither read the application nor
 * call its API. This script hands the core its settings, stands in for what the
 * sandbox takes away, and tells the framing page what the content reports.
 */
(function () {
  'use strict';

  var VERBS = /^https?:\/\/adlnet\.gov\/expapi\/verbs\/(attempted|answered|progressed|completed|passed|failed)$/;

  var holder = document.getElementById('__elgo_h5p_init');
  var init = JSON.parse(holder.textContent);
  // Not a secret, since the address of the page carries the nonce as well: this
  // only keeps it out of the way of content that looks through the page.
  holder.parentNode.removeChild(holder);
  window.H5PIntegration = init.integration;

  // The page has a single content.
  var content = init.integration.contents[Object.keys(init.integration.contents)[0]];
  var application = window.parent;
  // Goes on above the numbers of the page that was here before a reload.
  var sequence = init.sequence;

  // ---- what the sandbox takes away ----

  // Storage and cookies raise an error in a sandboxed page, and the core uses
  // them. These forget everything with the page.
  function memoryStorage() {
    var items = Object.create(null);
    return {
      getItem: function (key) { return key in items ? items[key] : null; },
      setItem: function (key, value) { items[key] = String(value); },
      removeItem: function (key) { delete items[key]; },
      clear: function () { items = Object.create(null); },
      key: function (index) { return Object.keys(items)[index] || null; },
      get length() { return Object.keys(items).length; }
    };
  }
  ['localStorage', 'sessionStorage'].forEach(function (name) {
    try {
      if (window[name]) return;
    } catch (e) { /* blocked by the sandbox */ }
    Object.defineProperty(window, name, { configurable: true, value: memoryStorage() });
  });
  try {
    document.cookie; // eslint-disable-line no-unused-expressions
  } catch (e) {
    var jar = Object.create(null);
    Object.defineProperty(document, 'cookie', {
      configurable: true,
      get: function () { return Object.keys(jar).map(function (name) { return name + '=' + jar[name]; }).join('; '); },
      set: function (line) {
        var pair = /^\s*([^=;]+)=([^;]*)/.exec(String(line));
        if (pair) jar[pair[1].trim()] = pair[2].trim();
      }
    });
  }

  // jQuery takes the files of the package for files of the same origin and adds
  // this header, for which browsers would ask the server's permission first.
  var setRequestHeader = XMLHttpRequest.prototype.setRequestHeader;
  XMLHttpRequest.prototype.setRequestHeader = function (name) {
    if (String(name).toLowerCase() === 'x-requested-with') return undefined;
    return setRequestHeader.apply(this, arguments);
  };

  // ---- xAPI ----

  function finite(value) {
    return typeof value === 'number' && isFinite(value) ? value : undefined;
  }

  function flag(value) {
    return typeof value === 'boolean' ? value : undefined;
  }

  // Statements about a part of the content, such as one question of a set, name
  // what they are a part of, or at least have an object of their own: questions
  // in a video do only that. Taking one for the whole would complete the
  // activity with the first answer.
  function isRoot(statement) {
    var activities = statement.context && statement.context.contextActivities;
    var parent = activities && activities.parent;
    if (Array.isArray(parent) ? parent.length > 0 : parent) return false;
    var object = statement.object && statement.object.id;
    return !object || object === content.url;
  }

  function report(statement) {
    var verb = statement && statement.verb && VERBS.exec(statement.verb.id);
    if (!verb) return;
    var result = statement.result || {};
    var score = result.score || {};
    // No names, no answers: only what is recorded leaves the page. The origin of
    // the application is not known here and is no secret to it: the response only
    // allows the application to frame this page.
    application.postMessage({
      type: 'statement',
      nonce: init.nonce,
      statement: {
        sequence: ++sequence,
        verb: verb[1],
        is_root: isRoot(statement),
        score: {
          raw: finite(score.raw), min: finite(score.min), max: finite(score.max), scaled: finite(score.scaled)
        },
        completion: flag(result.completion),
        success: flag(result.success),
        duration: typeof result.duration === 'string' ? result.duration : undefined
      }
    }, '*');
  }

  // Before the core starts, which waits for the same event but asks for it later:
  // content reports its first statement while it starts.
  document.addEventListener('DOMContentLoaded', function () {
    var H5P = window.H5P;
    if (!H5P || !H5P.externalDispatcher) return;
    H5P.externalDispatcher.on('xAPI', function (event) {
      report(event && event.data && event.data.statement);
    });
    // Older libraries ask for the folder of the content, which the core expects
    // to be named after a number.
    H5P.getContentPath = function () { return content.contentUrl; };
    // The core takes content without a bar for a part of the text around it, and
    // libraries then leave out their margins. Here it has the page to itself.
    H5P.externalDispatcher.on('initialized', function () {
      var bare = document.querySelector('.h5p-content.h5p-no-frame');
      if (!bare) return;
      bare.classList.replace('h5p-no-frame', 'h5p-frame');
      bare.style.border = '0';
      window.dispatchEvent(new Event('resize'));
    });
    // The core leaves this to a script of the framing page, which this
    // application does not need: the frame has a size of its own.
    window.addEventListener('resize', function () {
      (H5P.instances || []).forEach(function (instance) { H5P.trigger(instance, 'resize'); });
    });
  });
})();
