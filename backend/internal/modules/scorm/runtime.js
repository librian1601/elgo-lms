// SCORM runtime for the pages of a package. pkgserve puts this script and its
// state before the scripts of the package, in SCORM packages only.
//
// The page runs in a sandboxed frame with an opaque origin: it cannot reach the
// API object that an LMS usually keeps in a parent window, and SCORM calls must
// answer at once. So the data model lives here, in the window of the content,
// and changes are posted to the player, which saves them. The player trusts
// nothing in these messages; the server checks every value again.
(function () {
  'use strict';

  var stateNode = document.getElementById('__elgo_scorm_init');
  var ownScript = document.currentScript;
  var init = null;
  try {
    init = JSON.parse(stateNode.textContent);
  } catch (e) {
    return;
  }
  stateNode.remove();
  if (ownScript) ownScript.remove();

  var realParent = window.parent;
  var listen = window.addEventListener;
  var unlisten = window.removeEventListener;
  var later = window.setTimeout;
  var v12 = init.version === '1.2';
  var CARRY = 'elgo-scorm:';
  var AUTOSAVE_MS = 30000;
  var MAX_VALUE = 4096;
  var MAX_SUSPEND = 65536;
  var MAX_ELEMENTS = 4000;

  // ---- data model ----

  // Each element has an access (r, w or b for both) and a type. # stands for an
  // index. Elements without a rule do not exist.
  var INTERACTION_TYPES = 'true-false choice fill-in long-fill-in matching performance likert sequencing numeric other';
  var RULES = v12 ? {
    'cmi.core.student_id': 'r', 'cmi.core.student_name': 'r', 'cmi.core.credit': 'r', 'cmi.core.entry': 'r',
    'cmi.core.total_time': 'r', 'cmi.core.lesson_mode': 'r', 'cmi.core.lesson_location': 'b text',
    'cmi.core.lesson_status': 'b status', 'cmi.core.exit': 'w exit', 'cmi.core.session_time': 'w time',
    'cmi.core.score.raw': 'b number', 'cmi.core.score.min': 'b number', 'cmi.core.score.max': 'b number',
    'cmi.suspend_data': 'b suspend', 'cmi.launch_data': 'r', 'cmi.comments': 'b append', 'cmi.comments_from_lms': 'r',
    'cmi.objectives.#.id': 'b text', 'cmi.objectives.#.status': 'b status', 'cmi.objectives.#.score.raw': 'b number',
    'cmi.objectives.#.score.min': 'b number', 'cmi.objectives.#.score.max': 'b number',
    'cmi.student_data.mastery_score': 'r', 'cmi.student_data.max_time_allowed': 'r', 'cmi.student_data.time_limit_action': 'r',
    'cmi.student_preference.audio': 'b number', 'cmi.student_preference.language': 'b text',
    'cmi.student_preference.speed': 'b number', 'cmi.student_preference.text': 'b number',
    'cmi.interactions.#.id': 'w text', 'cmi.interactions.#.objectives.#.id': 'w text', 'cmi.interactions.#.time': 'w text',
    'cmi.interactions.#.type': 'w kind', 'cmi.interactions.#.correct_responses.#.pattern': 'w text',
    'cmi.interactions.#.weighting': 'w number', 'cmi.interactions.#.student_response': 'w text',
    'cmi.interactions.#.result': 'w result', 'cmi.interactions.#.latency': 'w time'
  } : {
    'cmi.learner_id': 'r', 'cmi.learner_name': 'r', 'cmi.credit': 'r', 'cmi.entry': 'r', 'cmi.mode': 'r',
    'cmi.total_time': 'r', 'cmi.launch_data': 'r', 'cmi.max_time_allowed': 'r', 'cmi.time_limit_action': 'r',
    'cmi.completion_threshold': 'r', 'cmi.scaled_passing_score': 'r', 'cmi.location': 'b text', 'cmi.exit': 'w exit',
    'cmi.session_time': 'w time', 'cmi.suspend_data': 'b suspend', 'cmi.completion_status': 'b completion',
    'cmi.success_status': 'b success', 'cmi.progress_measure': 'b unit', 'cmi.score.scaled': 'b scaled',
    'cmi.score.raw': 'b number', 'cmi.score.min': 'b number', 'cmi.score.max': 'b number',
    'cmi.comments_from_learner.#.comment': 'b text', 'cmi.comments_from_learner.#.location': 'b text',
    'cmi.comments_from_learner.#.timestamp': 'b text', 'cmi.comments_from_lms.#.comment': 'r',
    'cmi.comments_from_lms.#.location': 'r', 'cmi.comments_from_lms.#.timestamp': 'r',
    'cmi.learner_preference.audio_level': 'b positive', 'cmi.learner_preference.language': 'b text',
    'cmi.learner_preference.delivery_speed': 'b positive', 'cmi.learner_preference.audio_captioning': 'b captions',
    'cmi.objectives.#.id': 'b text', 'cmi.objectives.#.score.scaled': 'b scaled', 'cmi.objectives.#.score.raw': 'b number',
    'cmi.objectives.#.score.min': 'b number', 'cmi.objectives.#.score.max': 'b number',
    'cmi.objectives.#.success_status': 'b success', 'cmi.objectives.#.completion_status': 'b completion',
    'cmi.objectives.#.progress_measure': 'b unit', 'cmi.objectives.#.description': 'b text',
    'cmi.interactions.#.id': 'b text', 'cmi.interactions.#.type': 'b kind', 'cmi.interactions.#.objectives.#.id': 'b text',
    'cmi.interactions.#.timestamp': 'b text', 'cmi.interactions.#.correct_responses.#.pattern': 'b text',
    'cmi.interactions.#.weighting': 'b number', 'cmi.interactions.#.learner_response': 'b text',
    'cmi.interactions.#.result': 'b result', 'cmi.interactions.#.latency': 'b time', 'cmi.interactions.#.description': 'b text',
    'adl.nav.request': 'b text', 'adl.nav.request_valid.continue': 'r', 'adl.nav.request_valid.previous': 'r'
  };
  var ARRAYS = v12
    ? ['cmi.objectives', 'cmi.interactions', 'cmi.interactions.#.objectives', 'cmi.interactions.#.correct_responses']
    : ['cmi.comments_from_learner', 'cmi.comments_from_lms', 'cmi.objectives', 'cmi.interactions',
      'cmi.interactions.#.objectives', 'cmi.interactions.#.correct_responses'];
  var CHILDREN = v12 ? {
    'cmi.core': 'student_id,student_name,lesson_location,credit,lesson_status,entry,score,total_time,lesson_mode,exit,session_time',
    'cmi.core.score': 'raw,min,max', 'cmi.objectives': 'id,score,status', 'cmi.objectives.#.score': 'raw,min,max',
    'cmi.student_data': 'mastery_score,max_time_allowed,time_limit_action', 'cmi.student_preference': 'audio,language,speed,text',
    'cmi.interactions': 'id,objectives,time,type,correct_responses,weighting,student_response,result,latency'
  } : {
    'cmi.comments_from_learner': 'comment,location,timestamp', 'cmi.comments_from_lms': 'comment,location,timestamp',
    'cmi.learner_preference': 'audio_level,language,delivery_speed,audio_captioning', 'cmi.score': 'scaled,raw,min,max',
    'cmi.objectives': 'id,score,success_status,completion_status,progress_measure,description',
    'cmi.objectives.#.score': 'scaled,raw,min,max',
    'cmi.interactions': 'id,type,objectives,timestamp,correct_responses,weighting,learner_response,result,latency,description'
  };
  var SESSION_TIME = v12 ? 'cmi.core.session_time' : 'cmi.session_time';
  var DEFAULTS = v12
    ? { 'cmi.core.lesson_status': 'not attempted' }
    : {
      'cmi.completion_status': 'unknown', 'cmi.success_status': 'unknown', 'adl.nav.request': '_none_',
      'adl.nav.request_valid.continue': 'unknown', 'adl.nav.request_valid.previous': 'unknown'
    };

  // Errors by what went wrong, in the numbering of each version.
  var ERR = v12
    ? { none: 0, general: 101, argument: 201, noChildren: 202, noCount: 203, notRunning: 301, unknown: 401, keyword: 402, readOnly: 403, writeOnly: 404, type: 405, range: 405, index: 201, getIndex: 201 }
    : { none: 0, general: 101, argument: 201, noChildren: 301, noCount: 301, unknown: 401, keyword: 404, unset: 403, readOnly: 404, writeOnly: 405, type: 406, range: 407, depends: 408, index: 351, getIndex: 301 };
  var MESSAGES = v12 ? {
    0: 'No error', 101: 'General exception', 201: 'Invalid argument error', 202: 'Element cannot have children',
    203: 'Element not an array. Cannot have count', 301: 'Not initialized', 401: 'Not implemented error',
    402: 'Invalid set value, element is a keyword', 403: 'Element is read only', 404: 'Element is write only', 405: 'Incorrect data type'
  } : {
    0: 'No Error', 101: 'General Exception', 102: 'General Initialization Failure', 103: 'Already Initialized',
    104: 'Content Instance Terminated', 111: 'General Termination Failure', 112: 'Termination Before Initialization',
    113: 'Termination After Termination', 122: 'Retrieve Data Before Initialization', 123: 'Retrieve Data After Termination',
    132: 'Store Data Before Initialization', 133: 'Store Data After Termination', 142: 'Commit Before Initialization',
    143: 'Commit After Termination', 201: 'General Argument Error', 301: 'General Get Failure', 351: 'General Set Failure',
    391: 'General Commit Failure', 401: 'Undefined Data Model Element', 402: 'Unimplemented Data Model Element',
    403: 'Data Model Element Value Not Initialized', 404: 'Data Model Element Is Read Only',
    405: 'Data Model Element Is Write Only', 406: 'Data Model Element Type Mismatch',
    407: 'Data Model Element Value Out Of Range', 408: 'Data Model Dependency Not Established'
  };

  function has(object, key) { return Object.prototype.hasOwnProperty.call(object, key); }

  function words(list) {
    var set = Object.create(null);
    list.split(' ').forEach(function (word) { set[word.replace('_', ' ')] = true; });
    return function (value) { return set[value] ? '' : 'type'; };
  }

  // Returns the UTF-8 length, which is what the server counts.
  function bytes(value) { return unescape(encodeURIComponent(value)).length; }

  function text(limit) {
    return function (value) {
      try {
        return value.indexOf('\0') < 0 && bytes(value) <= limit ? '' : 'type';
      } catch (e) {
        return 'type'; // half of a surrogate pair
      }
    };
  }

  function number(lowest, highest) {
    return function (value) {
      if (v12 && value === '') return '';
      if (!/^-?(\d+(\.\d*)?|\.\d+)$/.test(value) || value.length > 40) return 'type';
      return +value < lowest || +value > highest ? 'range' : '';
    };
  }

  var anyNumber = number(-1e9, 1e9);
  var resultWord = words('correct incorrect wrong unanticipated neutral');
  var TYPES = {
    text: text(MAX_VALUE),
    append: text(MAX_VALUE),
    suspend: text(MAX_SUSPEND),
    number: anyNumber,
    positive: number(0, 1e9),
    unit: number(0, 1),
    scaled: number(-1, 1),
    captions: words('-1 0 1'),
    status: words('passed completed failed incomplete browsed not_attempted'),
    completion: words('completed incomplete not_attempted unknown'),
    success: words('passed failed unknown'),
    exit: words(v12 ? 'time-out suspend logout ' : 'time-out suspend logout normal '),
    kind: words(INTERACTION_TYPES),
    result: function (value) { return resultWord(value) && anyNumber(value); },
    time: function (value) {
      var pattern = v12
        ? /^\d{1,4}:\d{1,2}:\d{1,2}(\.\d{1,9})?$/
        : /^P(?=.)(\d{1,9}Y)?(\d{1,9}M)?(\d{1,9}D)?(T(?=.)(\d{1,9}H)?(\d{1,9}M)?(\d{1,9}(\.\d{1,9})?S)?)?$/;
      return pattern.test(value) ? '' : 'type';
    }
  };

  // ---- state ----

  var data = Object.create(null);
  var dirty = Object.create(null);
  var counts = Object.create(null);
  var running = false;
  var terminated = false;
  var timed = false; // the content reported its session time itself
  var started = 0;
  var lastError = 0;
  var leaving = false;
  var finishedLeaving = false;
  var sentLeaving = [];
  var ownName = window.name;

  Object.keys(DEFAULTS).forEach(function (key) { data[key] = DEFAULTS[key]; });
  Object.keys(init.values).forEach(function (key) { data[key] = init.values[key]; });

  function shape(key) { return key.replace(/\.(0|[1-9]\d*)(?=\.|$)/g, '.#'); }

  // Visits each array an element is in: "cmi.objectives" and 2 for
  // "cmi.objectives.2.id".
  function eachIndex(key, visit) {
    var parts = key.split('.');
    for (var i = 1; i < parts.length; i++) {
      if (/^\d+$/.test(parts[i]) && visit(parts.slice(0, i).join('.'), +parts[i]) === false) return false;
    }
    return true;
  }

  function recount() {
    counts = Object.create(null);
    Object.keys(data).forEach(function (key) {
      eachIndex(key, function (array, index) { counts[array] = Math.max(counts[array] || 0, index + 1); });
    });
  }

  // A page of the package that is left hands its state to the next one through
  // the name of the frame: what was just posted may not be saved yet when the
  // server writes the state of the next page.
  function carry() {
    window.name = CARRY + JSON.stringify({
      nonce: init.nonce, sco: init.sco_id, name: ownName, data: data, dirty: Object.keys(dirty), running: running,
      terminated: terminated, timed: timed, started: started, sent: sentLeaving
    });
  }

  function takeOver() {
    if (ownName.indexOf(CARRY) !== 0) return;
    var state = null;
    try {
      state = JSON.parse(ownName.slice(CARRY.length));
    } catch (e) { /* not ours after all */ }
    ownName = state && typeof state.name === 'string' ? state.name : '';
    window.name = ownName;
    if (!state || state.nonce !== init.nonce || state.sco !== init.sco_id) return;
    Object.keys(state.data).forEach(function (key) { data[key] = state.data[key]; });
    state.dirty.forEach(function (key) { dirty[key] = true; });
    running = state.running;
    terminated = state.terminated;
    timed = state.timed;
    started = state.started;
    // Sent again under the same id, which the player ignores if it got them.
    state.sent.forEach(function (message) { realParent.postMessage(message, '*'); });
  }

  takeOver();
  recount();

  // ---- messages ----

  var sequence = 0;

  function post(type, values) {
    var message = {
      nonce: init.nonce, type: type, sco_id: init.sco_id, values: values,
      id: Date.now().toString(36) + '-' + (++sequence) + '-' + Math.random().toString(36).slice(2, 10)
    };
    // The origin of the player is not known here and is no secret to it: the
    // response only allows the application to frame the launched page.
    realParent.postMessage(message, '*');
    if (leaving) sentLeaving.push(message);
  }

  function elapsed() {
    var seconds = Math.max(0, Math.round((Date.now() - started) / 1000));
    if (!v12) return 'PT' + seconds + 'S';
    function pad(n) { return (n < 10 ? '0' : '') + n; }
    return pad(Math.min(9999, Math.floor(seconds / 3600))) + ':' + pad(Math.floor(seconds / 60) % 60) + ':' + pad(seconds % 60);
  }

  function changes() {
    var values = {};
    Object.keys(dirty).forEach(function (key) { values[key] = data[key]; });
    dirty = Object.create(null);
    return values;
  }

  function send(type) {
    if (running && !timed) {
      data[SESSION_TIME] = elapsed();
      dirty[SESSION_TIME] = true;
    }
    post(type, changes());
  }

  function autosave() {
    if (running && Object.keys(dirty).length > 0) send('commit');
  }

  // ---- API ----

  function result(code, value) {
    lastError = code;
    return value;
  }

  function noArgument(value) { return value === undefined || value === null || String(value) === ''; }

  function initialize(argument) {
    if (!noArgument(argument)) return result(ERR.argument, 'false');
    if (running) return result(v12 ? 101 : 103, 'false');
    // Old SCORM 1.2 content finishes and starts again on each of its pages.
    if (terminated && !v12) return result(104, 'false');
    running = true;
    terminated = false;
    timed = false;
    started = Date.now();
    delete data[SESSION_TIME];
    delete dirty[SESSION_TIME];
    return result(0, 'true');
  }

  function terminate(argument) {
    if (!noArgument(argument)) return result(ERR.argument, 'false');
    if (!running) return result(v12 ? 301 : terminated ? 113 : 112, 'false');
    send('terminate');
    running = false;
    terminated = true;
    if (leaving) {
      finishedLeaving = true;
      carry();
    }
    return result(0, 'true');
  }

  function commit(argument) {
    if (!noArgument(argument)) return result(ERR.argument, 'false');
    if (!running) return result(v12 ? 301 : terminated ? 143 : 142, 'false');
    send('commit');
    if (leaving) carry();
    return result(0, 'true');
  }

  // SCORM 2004 lets the LMS decide by a threshold of the manifest.
  function read(key) {
    if (!v12) {
      var threshold = data[key === 'cmi.completion_status' ? 'cmi.completion_threshold' : 'cmi.scaled_passing_score'];
      if (threshold !== undefined && key === 'cmi.completion_status' && data['cmi.progress_measure'] !== undefined) {
        return +data['cmi.progress_measure'] >= +threshold ? 'completed' : 'incomplete';
      }
      if (threshold !== undefined && key === 'cmi.success_status' && data['cmi.score.scaled'] !== undefined) {
        return +data['cmi.score.scaled'] >= +threshold ? 'passed' : 'failed';
      }
    }
    return data[key];
  }

  function getValue(element) {
    if (!running) return result(v12 ? 301 : terminated ? 123 : 122, '');
    var key = element === undefined || element === null ? '' : String(element);
    if (key === '') return result(v12 ? 201 : 301, '');
    var general = shape(key);
    var keyword = /^(.*)\.(_children|_count|_version)$/.exec(general);
    if (keyword) {
      if (keyword[2] === '_version') return keyword[1] === 'cmi' ? result(0, v12 ? '3.4' : '1.0') : result(ERR.unknown, '');
      if (keyword[2] === '_children') return has(CHILDREN, keyword[1]) ? result(0, CHILDREN[keyword[1]]) : result(ERR.noChildren, '');
      if (ARRAYS.indexOf(keyword[1]) < 0) return result(ERR.noCount, '');
      return result(0, String(counts[key.slice(0, -'._count'.length)] || 0));
    }
    if (!has(RULES, general)) return result(ERR.unknown, '');
    if (RULES[general].charAt(0) === 'w') return result(ERR.writeOnly, '');
    var inside = eachIndex(key, function (array, index) { return index < (counts[array] || 0); });
    if (!inside) return result(ERR.getIndex, '');
    var value = read(key);
    if (value === undefined) return result(v12 ? 0 : ERR.unset, '');
    return result(0, value);
  }

  function setValue(element, raw) {
    if (!running) return result(v12 ? 301 : terminated ? 133 : 132, 'false');
    var key = element === undefined || element === null ? '' : String(element);
    var value = raw === undefined || raw === null ? '' : String(raw);
    if (key === '') return result(v12 ? 201 : 351, 'false');
    var general = shape(key);
    if (/\._(children|count|version)$/.test(general)) return result(ERR.keyword, 'false');
    if (!has(RULES, general)) return result(ERR.unknown, 'false');
    var rule = RULES[general].split(' ');
    if (rule[0] === 'r') return result(ERR.readOnly, 'false');
    // Arrays grow one by one.
    var inside = eachIndex(key, function (array, index) { return index <= (counts[array] || 0); });
    if (!inside) return result(ERR.index, 'false');
    if (!v12) {
      var record = /^(cmi\.(?:objectives|interactions)\.\d+)\.(.*)$/.exec(key);
      if (record && record[2] !== 'id' && data[record[1] + '.id'] === undefined) return result(ERR.depends, 'false');
    }
    if (rule[1] === 'append') value = (data[key] || '') + value;
    var problem = TYPES[rule[1]](value);
    if (problem) return result(ERR[problem], 'false');
    if (data[key] === undefined && Object.keys(data).length >= MAX_ELEMENTS) return result(v12 ? 101 : 351, 'false');
    if (key === SESSION_TIME) timed = true;
    if (data[key] !== value) {
      data[key] = value;
      if (key.indexOf('cmi.') === 0) dirty[key] = true;
      eachIndex(key, function (array, index) { counts[array] = Math.max(counts[array] || 0, index + 1); });
    }
    if (leaving) carry();
    return result(0, 'true');
  }

  function getLastError() { return String(lastError); }
  function getErrorString(code) { return MESSAGES[code] || ''; }
  function getDiagnostic(code) { return MESSAGES[noArgument(code) ? lastError : code] || ''; }

  var api = v12 ? {
    LMSInitialize: initialize, LMSFinish: terminate, LMSGetValue: getValue, LMSSetValue: setValue, LMSCommit: commit,
    LMSGetLastError: getLastError, LMSGetErrorString: getErrorString, LMSGetDiagnostic: getDiagnostic
  } : {
    Initialize: initialize, Terminate: terminate, GetValue: getValue, SetValue: setValue, Commit: commit,
    GetLastError: getLastError, GetErrorString: getErrorString, GetDiagnostic: getDiagnostic, version: '1.0'
  };
  var API_NAME = v12 ? 'API' : 'API_1484_11';
  var installed = api;

  function define(target, name, descriptor) {
    descriptor.configurable = true;
    try {
      Object.defineProperty(target, name, descriptor);
    } catch (e) { /* this browser does not allow it */ }
  }

  define(window, API_NAME, {
    enumerable: true,
    get: function () { return installed; },
    // Content often starts with "var API = null" before it searches.
    set: function (value) { if (value) installed = value; }
  });

  // Much content searches for the API from window.parent upwards, where reading
  // anything fails across origins. Here it finds the same object.
  var parentStandIn = {
    postMessage: function () { return realParent.postMessage.apply(realParent, arguments); },
    opener: null, closed: false, length: 1, focus: function () {}, blur: function () {}, close: function () {}
  };
  parentStandIn[API_NAME] = api;
  parentStandIn.parent = parentStandIn.top = parentStandIn.self = parentStandIn.window = parentStandIn;
  define(window, 'parent', { enumerable: true, get: function () { return parentStandIn; } });

  // Storage and cookies raise an error in a sandboxed page, which stops content
  // that does not expect it. These forget everything with the page.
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
    define(window, name, { value: memoryStorage() });
  });
  try {
    document.cookie; // eslint-disable-line no-unused-expressions
  } catch (e) {
    var jar = Object.create(null);
    define(document, 'cookie', {
      get: function () { return Object.keys(jar).map(function (name) { return name + '=' + jar[name]; }).join('; '); },
      set: function (line) {
        var pair = /^\s*([^=;]+)=([^;]*)/.exec(String(line));
        if (pair) jar[pair[1].trim()] = pair[2].trim();
      }
    });
  }

  // ---- leaving a page ----

  // Content saves its last changes in unload handlers. Browsers give up on
  // unload, and messages sent from there reach the player without a source. So
  // these handlers run on beforeunload, which nothing can cancel in this frame,
  // or on pagehide if that comes first.
  var unloadListeners = [];
  var unloadHandler = null;

  window.addEventListener = function (type, listener, options) {
    if (type !== 'unload') return listen.call(window, type, listener, options);
    if (listener && unloadListeners.indexOf(listener) < 0) unloadListeners.push(listener);
    return undefined;
  };
  window.removeEventListener = function (type, listener, options) {
    if (type !== 'unload') return unlisten.call(window, type, listener, options);
    unloadListeners = unloadListeners.filter(function (known) { return known !== listener; });
    return undefined;
  };
  define(window, 'onunload', {
    enumerable: true,
    get: function () { return unloadHandler; },
    set: function (handler) { unloadHandler = typeof handler === 'function' ? handler : null; }
  });
  document.addEventListener('DOMContentLoaded', function () {
    var code = document.body && document.body.getAttribute('onunload');
    if (!code) return;
    document.body.removeAttribute('onunload');
    // Compiled by the browser as a handler, since the policy forbids eval.
    var holder = document.createElement('i');
    holder.setAttribute('onclick', code);
    unloadHandler = holder.onclick;
  });

  function leave() {
    if (leaving) return;
    leaving = true;
    var event = new Event('unload');
    unloadListeners.concat(unloadHandler ? [unloadHandler] : []).forEach(function (listener) {
      try {
        if (typeof listener === 'function') listener.call(window, event);
        else listener.handleEvent(event);
      } catch (e) {
        console.error(e);
      }
    });
    if (running) send('commit');
    carry();
    // The page may stay after all, such as after a link to a download.
    later.call(window, function () {
      if (finishedLeaving && terminated) {
        running = true;
        terminated = false;
        timed = false;
        started = Date.now();
      }
      leaving = finishedLeaving = false;
      sentLeaving = [];
      window.name = ownName;
    }, 3000);
  }

  listen.call(window, 'beforeunload', leave);
  listen.call(window, 'pagehide', leave);
  document.addEventListener('visibilitychange', function () {
    if (document.visibilityState === 'hidden') autosave();
  });
  window.setInterval(autosave, AUTOSAVE_MS);

  // ---- the player and nested pages ----

  var waiting = null;

  // The player asks a page to end before it removes the frame.
  function end() {
    window.dispatchEvent(new Event('beforeunload', { cancelable: true }));
    window.dispatchEvent(new Event('pagehide'));
    var left = window.length;
    var done = false;
    function finish() {
      if (done) return;
      done = true;
      waiting = null;
      send('ended');
    }
    if (left === 0) {
      finish();
      return;
    }
    waiting = function () { if (--left === 0) finish(); };
    for (var i = 0; i < window.length; i++) {
      window.frames[i].postMessage({ nonce: init.nonce, type: 'end' }, '*');
    }
    later.call(window, finish, 400);
  }

  listen.call(window, 'message', function (event) {
    var message = event.data;
    if (!message || typeof message !== 'object' || message.nonce !== init.nonce) return;
    if (event.source === realParent) {
      if (message.type === 'end') end();
      return;
    }
    // A frame of the package has a runtime of its own and only reaches this
    // page. Its messages go on to the player.
    if (message.type === 'commit' || message.type === 'terminate') {
      realParent.postMessage(message, '*');
    } else if (message.type === 'ended') {
      realParent.postMessage({
        nonce: message.nonce, type: 'commit', sco_id: message.sco_id, values: message.values, id: message.id
      }, '*');
      if (waiting) waiting();
    }
  });
})();
