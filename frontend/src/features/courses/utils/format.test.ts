import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { ApiError } from '../../../api/types.ts'
import { toFormError } from './format.ts'

const message = (error: unknown, locale: 'id' | 'en') => toFormError(error, {}, {}, locale).message

describe('toFormError', () => {
  it('blames the connection when fetch gets no answer or is cut off', () => {
    for (const error of [
      new TypeError('Failed to fetch'),
      new DOMException('The operation was aborted.', 'AbortError'),
      new DOMException('The operation timed out.', 'TimeoutError'),
    ]) {
      assert.match(message(error, 'id'), /^Tidak dapat terhubung ke server/)
      assert.match(message(error, 'en'), /^Unable to connect to the server/)
    }
  })

  it('does not blame the connection for a fault of the app', () => {
    for (const error of [new RangeError('Invalid time value'), new Error('boom'), 'boom', null]) {
      assert.match(message(error, 'id'), /^Terjadi kesalahan tak terduga di aplikasi/)
      assert.match(message(error, 'en'), /^Something went wrong in the app/)
    }
  })

  it('keeps the messages of the server and of the form', () => {
    const invalid = new ApiError(400, 'validation_failed', 'invalid', {
      close_at: 'must be after open_at',
      open_at: 'Isian khusus.',
    })
    assert.deepEqual(toFormError(invalid, {}, {}, 'id'), {
      message: 'Periksa kembali isian Anda.',
      fields: {
        close_at: 'Waktu tutup harus lebih lambat daripada waktu buka.',
        open_at: 'Isian khusus.',
      },
    })
    const forbidden = new ApiError(403, 'forbidden', 'forbidden')
    assert.equal(toFormError(forbidden, { 403: 'Tidak boleh.' }, {}, 'id').message, 'Tidak boleh.')
  })
})
