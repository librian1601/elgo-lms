import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { initialMediaState, nextMediaState } from './mediaLoading.ts'
import type { MediaEvent, MediaState } from './mediaLoading.ts'

function run(start: MediaState, events: readonly MediaEvent[]): MediaState {
  return events.reduce(nextMediaState, start)
}

describe('initialMediaState', () => {
  it('is loaded for an image already decoded', () => {
    assert.equal(
      initialMediaState({ complete: true, naturalWidth: 320, hasSource: true, pending: false }),
      'loaded',
    )
  })

  it('stays loaded while a fresh authorized copy downloads', () => {
    assert.equal(
      initialMediaState({ complete: true, naturalWidth: 320, hasSource: true, pending: true }),
      'loaded',
    )
  })

  it('is loading while the image is on its way', () => {
    assert.equal(
      initialMediaState({ complete: false, naturalWidth: 0, hasSource: true, pending: false }),
      'loading',
    )
  })

  it('is loading while authorized course media is fetched, even if the plain source failed', () => {
    assert.equal(
      initialMediaState({ complete: true, naturalWidth: 0, hasSource: true, pending: true }),
      'loading',
    )
  })

  it('is an error for an image that finished without a picture', () => {
    assert.equal(
      initialMediaState({ complete: true, naturalWidth: 0, hasSource: true, pending: false }),
      'error',
    )
  })
})

describe('nextMediaState', () => {
  it('goes from loading to loaded', () => {
    assert.equal(run('loading', ['load']), 'loaded')
  })

  it('goes from loading to error', () => {
    assert.equal(run('loading', ['error']), 'error')
  })

  it('retries from error: loading again, then loaded', () => {
    assert.equal(run('error', ['retry']), 'loading')
    assert.equal(run('loading', ['error', 'retry', 'load']), 'loaded')
  })

  it('can fail again after a retry, and be retried once more', () => {
    assert.equal(run('loading', ['error', 'retry', 'error']), 'error')
    assert.equal(run('loading', ['error', 'retry', 'error', 'retry', 'load']), 'loaded')
  })

  it('keeps a good image on screen when a later copy fails', () => {
    assert.equal(run('loaded', ['error']), 'loaded')
  })
})
