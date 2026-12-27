// Runs the script the server puts into the pages of SCORM packages, which is
// plain JavaScript in the backend, against a small stand-in for a browser window.

import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'
import { createContext, runInContext } from 'node:vm'
import { isRecord } from '../../../api/types.ts'
import { readRuntimeMessage } from './scormLogic.ts'
import type { RuntimeMessage } from './scormLogic.ts'

const SOURCE = readFileSync(
  new URL('../../../../../backend/internal/modules/scorm/runtime.js', import.meta.url),
  'utf8',
)

type Listener = (event: unknown) => void

class Listeners {
  readonly #all = new Map<string, Listener[]>()
  add(type: string, listener: Listener) {
    this.#all.set(type, [...(this.#all.get(type) ?? []), listener])
  }
  emit(type: string, event: unknown) {
    for (const listener of this.#all.get(type) ?? []) {
      listener(event)
    }
  }
}

interface PageOptions {
  readonly version?: '1.2' | '2004'
  readonly values?: Readonly<Record<string, string>>
  /** The name the frame kept from the page before. */
  readonly name?: string
  readonly nonce?: string
}

/** Opens a page with the runtime and returns what content and player see. */
function openPage({ version = '1.2', values = {}, name = '', nonce = 'n1' }: PageOptions = {}) {
  const posted: unknown[] = []
  const player = { postMessage: (message: unknown) => void posted.push(structuredClone(message)) }
  const onWindow = new Listeners()
  const onDocument = new Listeners()
  const state = JSON.stringify({ nonce, version, sco_id: 'sco', values })
  const page = createContext({
    parent: player,
    name,
    length: 0,
    frames: {},
    document: {
      currentScript: { remove: () => {} },
      visibilityState: 'visible',
      body: null,
      cookie: '',
      getElementById: () => ({ textContent: state, remove: () => {} }),
      addEventListener: (type: string, listener: Listener) => onDocument.add(type, listener),
    },
    addEventListener: (type: string, listener: Listener) => onWindow.add(type, listener),
    removeEventListener: () => {},
    dispatchEvent: (event: Event) => onWindow.emit(event.type, event),
    setTimeout: () => 0,
    setInterval: () => 0,
    unescape,
    console,
    Event,
  })
  runInContext('globalThis.window = globalThis', page)
  runInContext(SOURCE, page)

  const run = (code: string): unknown => runInContext(code, page)
  const api = version === '1.2' ? 'API' : 'API_1484_11'
  const prefix = version === '1.2' ? 'LMS' : ''
  const text = (value: unknown) => (typeof value === 'string' ? value : assert.fail(typeof value))
  const call = (method: string, ...args: readonly string[]) =>
    text(run(`${api}.${prefix}${method}(${args.map((arg) => JSON.stringify(arg)).join(',')})`))
  return {
    run,
    call,
    get: (key: string) => call('GetValue', key),
    set: (key: string, value: string) => call('SetValue', key, value),
    error: () => call('GetLastError'),
    /** The messages as the player reads them. */
    messages: (): readonly RuntimeMessage[] =>
      posted.map(
        (data) =>
          readRuntimeMessage({ source: player, origin: 'null', data }, player, {
            nonce,
            sco_id: 'sco',
          }) ?? assert.fail(`unreadable message ${JSON.stringify(data)}`),
      ),
    end: () => onWindow.emit('message', { source: player, data: { nonce, type: 'end' } }),
    receive: (event: unknown) => onWindow.emit('message', event),
    leave: () => {
      onWindow.emit('beforeunload', {})
      onWindow.emit('pagehide', {})
      return text(run('window.name'))
    },
  }
}

describe('SCORM 1.2 runtime', () => {
  it('goes through a session', () => {
    const page = openPage({
      values: { 'cmi.core.student_name': 'Siti Aminah', 'cmi.core.entry': 'ab-initio' },
    })
    assert.equal(page.run('typeof API_1484_11'), 'undefined')
    assert.equal(page.get('cmi.core.student_name'), '')
    assert.equal(page.error(), '301')
    assert.equal(page.call('Initialize', ''), 'true')
    assert.equal(page.get('cmi.core.student_name'), 'Siti Aminah')
    assert.equal(page.get('cmi.core.lesson_status'), 'not attempted')
    assert.equal(page.set('cmi.core.lesson_status', 'passed'), 'true')
    assert.equal(page.set('cmi.core.score.raw', '85'), 'true')
    assert.equal(page.set('cmi.core.session_time', '00:05:30'), 'true')
    assert.equal(page.get('cmi.core.score.raw'), '85')
    assert.equal(page.messages().length, 0)

    assert.equal(page.call('Commit', ''), 'true')
    assert.equal(page.set('cmi.suspend_data', 'halaman=3'), 'true')
    assert.equal(page.call('Finish', ''), 'true')
    assert.equal(page.set('cmi.suspend_data', 'terlambat'), 'false')
    const [first, second, ...rest] = page.messages()
    assert.equal(rest.length, 0)
    assert.equal(first?.type, 'commit')
    assert.deepEqual(first?.values, {
      'cmi.core.lesson_status': 'passed',
      'cmi.core.score.raw': '85',
      'cmi.core.session_time': '00:05:30',
    })
    // Only what changed since.
    assert.equal(second?.type, 'terminate')
    assert.deepEqual(second?.values, { 'cmi.suspend_data': 'halaman=3' })
    assert.notEqual(first?.id, second?.id)
  })

  it('refuses what the data model does not allow', () => {
    const page = openPage()
    page.call('Initialize', '')
    const refused = [
      ['cmi.core.student_name', 'Orang lain', '403'],
      ['cmi.core.total_time', '10:00:00', '403'],
      ['cmi.core.lesson_status', 'lulus', '405'],
      ['cmi.core.score.raw', 'delapan', '405'],
      ['cmi.core.session_time', 'PT5M', '405'],
      ['cmi.core.lesson_location', 'x'.repeat(4097), '405'],
      ['cmi.suspend_data', 'x'.repeat(65_537), '405'],
      ['cmi.unknown', 'x', '401'],
      ['cmi.interactions.4.id', 'x', '201'],
      ['cmi.interactions._count', '4', '402'],
    ] as const
    for (const [key, value, code] of refused) {
      assert.equal(page.set(key, value), 'false', key)
      assert.equal(page.error(), code, key)
    }
    assert.equal(page.get('cmi.core.session_time'), '')
    assert.equal(page.error(), '404')
    assert.equal(page.set('cmi.suspend_data', 'x'.repeat(65_536)), 'true')
    assert.equal(page.error(), '0')
  })

  it('counts the interactions', () => {
    const page = openPage({ values: { 'cmi.objectives.0.id': 'o1' } })
    page.call('Initialize', '')
    assert.equal(page.get('cmi.interactions._count'), '0')
    assert.equal(page.set('cmi.interactions.0.id', 'q1'), 'true')
    assert.equal(page.set('cmi.interactions.0.result', 'wrong'), 'true')
    assert.equal(page.set('cmi.interactions.1.id', 'q2'), 'true')
    assert.equal(page.get('cmi.interactions._count'), '2')
    assert.equal(page.get('cmi.objectives._count'), '1')
  })

  it('is found from the parent window and survives a variable of the same name', () => {
    const page = openPage()
    assert.equal(page.run('window.parent.API.LMSInitialize("")'), 'true')
    assert.equal(page.run('window.parent.parent === window.parent'), true)
    page.run('var API = null')
    assert.equal(page.get('cmi.core.lesson_status'), 'not attempted')
  })
})

describe('SCORM 2004 runtime', () => {
  it('goes through a session', () => {
    const page = openPage({ version: '2004', values: { 'cmi.learner_id': 'u1' } })
    assert.equal(page.run('typeof API'), 'undefined')
    assert.equal(page.call('Terminate', ''), 'false')
    assert.equal(page.error(), '112')
    assert.equal(page.call('Initialize', ''), 'true')
    assert.equal(page.get('cmi.learner_id'), 'u1')
    assert.equal(page.get('cmi.location'), '')
    assert.equal(page.error(), '403')
    assert.equal(page.set('cmi.score.scaled', '0.85'), 'true')
    assert.equal(page.set('cmi.completion_status', 'completed'), 'true')
    assert.equal(page.set('cmi.session_time', 'PT5M30S'), 'true')
    assert.equal(page.set('cmi.score.scaled', '1.5'), 'false')
    assert.equal(page.error(), '407')
    assert.equal(page.set('cmi.interactions.0.type', 'choice'), 'false')
    assert.equal(page.error(), '408')
    assert.equal(page.call('Terminate', ''), 'true')
    assert.equal(page.call('Initialize', ''), 'false')
    assert.equal(page.error(), '104')
    assert.deepEqual(
      page.messages().map(({ type, values }) => ({ type, values })),
      [
        {
          type: 'terminate',
          values: {
            'cmi.score.scaled': '0.85',
            'cmi.completion_status': 'completed',
            'cmi.session_time': 'PT5M30S',
          },
        },
      ],
    )
  })

  it('decides by the thresholds of the manifest', () => {
    const page = openPage({
      version: '2004',
      values: { 'cmi.scaled_passing_score': '0.8', 'cmi.completion_threshold': '0.5' },
    })
    page.call('Initialize', '')
    assert.equal(page.get('cmi.success_status'), 'unknown')
    page.set('cmi.score.scaled', '0.8')
    page.set('cmi.progress_measure', '0.4')
    assert.equal(page.get('cmi.success_status'), 'passed')
    assert.equal(page.get('cmi.completion_status'), 'incomplete')
  })
})

describe('leaving a page', () => {
  it('runs the unload handlers of the content first', () => {
    const page = openPage()
    page.call('Initialize', '')
    page.run(`window.addEventListener('unload', function () {
      API.LMSSetValue('cmi.core.lesson_location', 'akhir'); API.LMSFinish('');
    })`)
    page.leave()
    const messages = page.messages()
    assert.equal(messages.length, 1)
    assert.equal(messages[0]?.type, 'terminate')
    assert.equal(messages[0]?.values['cmi.core.lesson_location'], 'akhir')
  })

  it('hands unsaved state to the next page of the package, and only to that', () => {
    const first = openPage()
    first.call('Initialize', '')
    first.set('cmi.core.lesson_location', 'halaman-2')
    const name = first.leave()

    const second = openPage({ name })
    assert.equal(second.get('cmi.core.lesson_location'), 'halaman-2')
    assert.equal(second.run('window.name'), '')
    // Sent again under the same id, which the player has seen.
    assert.equal(second.messages()[0]?.id, first.messages()[0]?.id)

    const other = openPage({ name, nonce: 'n2' })
    other.call('Initialize', '')
    assert.equal(other.get('cmi.core.lesson_location'), '')
    assert.equal(other.messages().length, 0)
  })

  it('ends when the player asks, and for nobody else', () => {
    const page = openPage()
    page.call('Initialize', '')
    page.set('cmi.core.lesson_location', 'halaman-3')
    page.receive({ source: {}, data: { nonce: 'n1', type: 'end' } })
    page.receive({ source: null, data: { nonce: 'other', type: 'end' } })
    assert.equal(page.messages().length, 0)
    page.end()
    const messages = page.messages()
    assert.deepEqual(
      messages.map((message) => message.type),
      ['commit', 'ended'],
    )
    const values = Object.assign({}, ...messages.map((message) => message.values))
    assert.ok(isRecord(values))
    assert.equal(values['cmi.core.lesson_location'], 'halaman-3')
    assert.match(String(values['cmi.core.session_time']), /^\d\d:\d\d:\d\d$/)
  })
})
