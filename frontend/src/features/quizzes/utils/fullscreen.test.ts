import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  enterFullscreen,
  exitFullscreen,
  fullscreenGate,
  fullscreenSupported,
  isFullscreen,
  isStrictExam,
} from './fullscreen.ts'
import type { FullscreenDocument, FullscreenGateInput } from './fullscreen.ts'

const strictActive: FullscreenGateInput = {
  strict: true,
  active: true,
  supported: true,
  fullscreen: false,
  refused: false,
}

describe('isStrictExam', () => {
  it('locks participants of strict exams only', () => {
    assert.equal(isStrictExam({ exam_mode: 'strict', is_preview: false }), true)
    assert.equal(isStrictExam({ exam_mode: 'strict' }), true)
    assert.equal(isStrictExam({ exam_mode: 'standard', is_preview: false }), false)
  })

  it('never locks a teacher preview in', () => {
    assert.equal(isStrictExam({ exam_mode: 'strict', is_preview: true }), false)
  })

  it('reads an attempt without a mode (an older snapshot) as standard', () => {
    assert.equal(isStrictExam({}), false)
  })
})

describe('fullscreenGate', () => {
  it('stays off for standard exams, whatever the browser does', () => {
    for (const fullscreen of [true, false]) {
      for (const supported of [true, false]) {
        assert.equal(
          fullscreenGate({ ...strictActive, strict: false, fullscreen, supported }),
          'off',
        )
      }
    }
  })

  it('covers a strict exam opened or left out of fullscreen', () => {
    assert.equal(fullscreenGate(strictActive), 'required')
  })

  it('shows a strict exam in fullscreen', () => {
    assert.equal(fullscreenGate({ ...strictActive, fullscreen: true }), 'satisfied')
  })

  it('warns instead of locking when the browser has no fullscreen', () => {
    assert.equal(fullscreenGate({ ...strictActive, supported: false }), 'unsupported')
  })

  it('warns instead of locking when the browser refused the request', () => {
    assert.equal(fullscreenGate({ ...strictActive, refused: true }), 'unsupported')
    // Fullscreen reached later still counts.
    assert.equal(fullscreenGate({ ...strictActive, refused: true, fullscreen: true }), 'satisfied')
  })

  it('turns off once the attempt is no longer open', () => {
    assert.equal(fullscreenGate({ ...strictActive, active: false }), 'off')
  })
})

interface FakeDocument extends FullscreenDocument {
  fullscreenElement: Element | null
  requests: number
  exits: number
}

function fakeDocument(options: { enabled?: boolean; refuse?: boolean; failExit?: boolean } = {}) {
  const root = {} as Element
  const doc: FakeDocument = {
    fullscreenEnabled: options.enabled ?? true,
    fullscreenElement: null,
    requests: 0,
    exits: 0,
    documentElement: {
      requestFullscreen: () => {
        doc.requests += 1
        if (options.refuse === true) {
          return Promise.reject(new TypeError('Permissions check failed'))
        }
        doc.fullscreenElement = root
        return Promise.resolve()
      },
    },
    exitFullscreen: () => {
      doc.exits += 1
      if (options.failExit === true) {
        return Promise.reject(new TypeError('Not in fullscreen'))
      }
      doc.fullscreenElement = null
      return Promise.resolve()
    },
  }
  return doc
}

describe('fullscreen calls', () => {
  it('detects support from fullscreenEnabled and requestFullscreen', () => {
    assert.equal(fullscreenSupported(fakeDocument()), true)
    assert.equal(fullscreenSupported(fakeDocument({ enabled: false })), false)
    assert.equal(fullscreenSupported({ documentElement: {} }), false)
    assert.equal(fullscreenSupported(null), false)
  })

  it('enters fullscreen once and reports it', async () => {
    const doc = fakeDocument()
    assert.equal(await enterFullscreen(doc), true)
    assert.equal(isFullscreen(doc), true)
    assert.equal(await enterFullscreen(doc), true)
    assert.equal(doc.requests, 1)
  })

  it('asks synchronously, inside the click that calls it', () => {
    const doc = fakeDocument()
    void enterFullscreen(doc)
    assert.equal(doc.requests, 1)
  })

  it('reports a refusal without throwing', async () => {
    const doc = fakeDocument({ refuse: true })
    assert.equal(await enterFullscreen(doc), false)
    assert.equal(isFullscreen(doc), false)
  })

  it('does not ask an unsupported browser', async () => {
    const doc = fakeDocument({ enabled: false })
    assert.equal(await enterFullscreen(doc), false)
    assert.equal(doc.requests, 0)
  })

  it('exits only when in fullscreen, and never throws', async () => {
    const doc = fakeDocument()
    await exitFullscreen(doc)
    assert.equal(doc.exits, 0)

    await enterFullscreen(doc)
    await exitFullscreen(doc)
    assert.equal(doc.exits, 1)
    assert.equal(isFullscreen(doc), false)

    const failing = fakeDocument({ failExit: true })
    await enterFullscreen(failing)
    await assert.doesNotReject(exitFullscreen(failing))
  })
})
