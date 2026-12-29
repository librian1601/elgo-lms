import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { isCertificateTemplate, isCertificateVerification } from '../guards.ts'
import { VERIFY_CERTIFICATE_ROUTE, verifyCertificateRoute } from '../routes.ts'
import { sampleText } from '../labels.ts'
import type {
  CertificateElement,
  CertificateGradeBand,
  CertificateLayouts,
  CertificateTemplateInput,
} from '../types.ts'
import {
  MAX_BACKGROUND_BYTES,
  MAX_ELEMENTS,
  centerElement,
  changeOrientation,
  checkBackgroundFile,
  cleanTemplateInput,
  createElement,
  dragElement,
  elementIndexOfField,
  fontSizeToPageWidthPct,
  formatCertificateCode,
  isCertificateCode,
  isHexColor,
  isSameTemplate,
  moveElement,
  nudgeElement,
  pageAspectRatio,
  parseHexColor,
  parseNumberInput,
  resetLayout,
  resizeElement,
  toTemplateInput,
  validateTemplate,
} from './certificateTemplate.ts'
import {
  MAX_GRADE_BANDS,
  SAMPLE_FINAL_PERCENT,
  addBand,
  bandOf,
  sortScale,
  uncoveredBelow,
  usesScale,
} from './transcript.ts'

const NAME: CertificateElement = {
  id: 'student-name',
  key: '{{student_name}}',
  x_pct: 10,
  y_pct: 33,
  width_pct: 80,
  height_pct: 15,
  font_family: 'sans_bold',
  font_size: 34,
  color: '#1F2933',
  align: 'center',
  visible: true,
}

const QR: CertificateElement = {
  id: 'qr-code',
  key: '{{qr_code}}',
  x_pct: 79,
  y_pct: 73,
  width_pct: 10,
  height_pct: 14.1,
  font_family: 'sans',
  font_size: 12,
  color: '#1F2933',
  align: 'center',
  visible: true,
}

const LAYOUTS: CertificateLayouts = {
  landscape: [NAME, QR],
  portrait: [
    { ...NAME, y_pct: 28, height_pct: 10 },
    { ...QR, x_pct: 42, y_pct: 68, width_pct: 16, height_pct: 11.3 },
  ],
}

const SCALE: CertificateGradeBand[] = [
  { min_score: 90, letter: 'A', predicate: 'Sangat Baik' },
  { min_score: 80, letter: 'B', predicate: 'Baik' },
  { min_score: 70, letter: 'C', predicate: 'Cukup' },
  { min_score: 60, letter: 'D', predicate: 'Kurang' },
  { min_score: 0, letter: 'E', predicate: 'Sangat Kurang' },
]

const DRAFT: CertificateTemplateInput = {
  title: '',
  is_enabled: false,
  auto_issue_on_completion: true,
  orientation: 'landscape',
  code_prefix: 'ELGO',
  elements: LAYOUTS.landscape,
  transcript_config: {
    enabled: false,
    mode: 'detailed',
    title: '',
    show_letter_grade: true,
    show_predicate: true,
    show_item_weights: true,
    grade_scale: SCALE,
  },
}

function withScale(grade_scale: CertificateGradeBand[]): CertificateTemplateInput {
  return { ...DRAFT, transcript_config: { ...DRAFT.transcript_config, grade_scale } }
}

describe('positions on the canvas', () => {
  it('keeps the whole box on the page when it is moved', () => {
    assert.deepEqual(
      [moveElement(NAME, -12, -3), moveElement(NAME, 95, 99)].map((e) => [e.x_pct, e.y_pct]),
      [
        [0, 0],
        [20, 85],
      ],
    )
  })

  it('rounds to a tenth of a percent', () => {
    const moved = moveElement(QR, 12.3456, 7.891)
    assert.equal(moved.x_pct, 12.3)
    assert.equal(moved.y_pct, 7.9)
  })

  it('turns pointer pixels into percentages of the page', () => {
    const moved = dragElement(QR, -100, 50, { width: 1000, height: 500 })
    assert.equal(moved.x_pct, 69)
    assert.equal(moved.y_pct, 83)
  })

  it('clamps a drag that leaves the page and ignores a page without a size', () => {
    const moved = dragElement(QR, 5000, 5000, { width: 1000, height: 500 })
    assert.equal(moved.x_pct, 90)
    assert.equal(moved.y_pct, 85.9)
    assert.equal(dragElement(QR, 10, 10, { width: 0, height: 0 }), QR)
  })

  it('moves by arrow keys, further with Shift, and ignores other keys', () => {
    assert.equal(nudgeElement(QR, 'ArrowLeft', false)?.x_pct, 78.5)
    assert.equal(nudgeElement(QR, 'ArrowDown', true)?.y_pct, 78)
    assert.equal(nudgeElement(QR, 'ArrowRight', true)?.x_pct, 84)
    assert.equal(nudgeElement(QR, 'Enter', false), null)
  })

  it('centers a box horizontally and leaves its height on the page alone', () => {
    const centered = centerElement(QR)
    assert.equal(centered.x_pct, 45)
    assert.equal(centered.y_pct, QR.y_pct)
  })

  it('limits the width to what is left of the page', () => {
    assert.equal(resizeElement(NAME, 200, 'landscape').width_pct, 90)
    assert.equal(resizeElement(NAME, 1, 'landscape').width_pct, 5)
    assert.equal(resizeElement(NAME, 50, 'landscape').height_pct, NAME.height_pct)
  })

  it('keeps a QR code square in both orientations', () => {
    for (const orientation of ['landscape', 'portrait'] as const) {
      const qr = resizeElement({ ...QR, x_pct: 0, y_pct: 0 }, 20, orientation)
      const ratio = (qr.width_pct / qr.height_pct) * pageAspectRatio(orientation)
      assert.ok(Math.abs(ratio - 1) < 0.01, `${orientation}: ${ratio}`)
    }
  })

  it('scales a font size with the page width', () => {
    // 72 pt is one inch, 25.4 mm.
    assert.ok(Math.abs(fontSizeToPageWidthPct(72, 'landscape') - (25.4 / 297) * 100) < 1e-9)
    assert.ok(Math.abs(fontSizeToPageWidthPct(72, 'portrait') - (25.4 / 210) * 100) < 1e-9)
  })
})

describe('default layouts', () => {
  it('restores the preset of the current orientation and nothing else', () => {
    const changed = { ...DRAFT, title: 'Kelas Fisika', elements: [moveElement(NAME, 0, 0)] }
    const reset = resetLayout(changed, LAYOUTS)
    assert.deepEqual(reset.elements, LAYOUTS.landscape)
    assert.equal(reset.title, 'Kelas Fisika')
  })

  it('switches an untouched preset together with the orientation', () => {
    const portrait = changeOrientation(DRAFT, 'portrait', LAYOUTS)
    assert.equal(portrait.orientation, 'portrait')
    assert.deepEqual(portrait.elements, LAYOUTS.portrait)
    assert.ok(isSameTemplate(changeOrientation(portrait, 'landscape', LAYOUTS), DRAFT))
  })

  it('keeps the positions of a layout that was edited', () => {
    const own = moveElement(NAME, 4, 60)
    const portrait = changeOrientation({ ...DRAFT, elements: [own, QR] }, 'portrait', LAYOUTS)
    assert.deepEqual(portrait.elements[0], own)
    assert.equal(portrait.elements[1]?.width_pct, QR.width_pct)
    assert.equal(portrait.elements[1]?.height_pct, 7.1)
  })

  it('gives every added element an id of its own', () => {
    const first = createElement('custom_text', 'Kepala Sekolah', [], 'landscape')
    const second = createElement('custom_text', 'Guru', [first], 'landscape')
    const third = createElement('custom_text', 'Guru', [first, second], 'landscape')
    assert.deepEqual([first.id, second.id, third.id], ['text', 'text-2', 'text-3'])
    assert.equal(first.static_text, 'Kepala Sekolah')
    assert.equal(createElement('{{qr_code}}', '', [], 'landscape').static_text, undefined)
    assert.deepEqual(validateTemplate({ ...DRAFT, elements: [first, second, third] }), {})
  })
})

describe('hex colors and numbers', () => {
  it('accepts six hex digits only', () => {
    assert.ok(isHexColor('#1f2933'))
    for (const invalid of ['#FFF', '1F2933', '#1F29333', '#GG0000', 'red', '', '#1F2933;']) {
      assert.equal(isHexColor(invalid), false, invalid)
    }
  })

  it('completes a color typed without the hash', () => {
    assert.equal(parseHexColor(' 1f2933 '), '#1F2933')
    assert.equal(parseHexColor('#abcdef'), '#ABCDEF')
    assert.equal(parseHexColor('#12'), null)
  })

  it('reads decimals with a point or a comma', () => {
    assert.equal(parseNumberInput('12,5'), 12.5)
    assert.equal(parseNumberInput(' 7.25 '), 7.25)
    for (const invalid of ['', '-', '1,2,3', '1e3', 'abc', '5.']) {
      assert.equal(parseNumberInput(invalid), null, invalid)
    }
  })
})

describe('template form', () => {
  it('accepts the preset', () => {
    assert.deepEqual(validateTemplate(DRAFT), {})
  })

  it('names each problem by its field', () => {
    const errors = validateTemplate({
      ...DRAFT,
      title: 'x'.repeat(201),
      code_prefix: 'EL GO!',
      elements: [
        { ...NAME, color: 'red', font_size: 100 },
        { ...NAME, id: 'text', key: 'custom_text', static_text: '   ' },
        { ...NAME, id: 'text-2', key: 'custom_text', static_text: 'x'.repeat(201) },
        { ...NAME, id: 'wide', x_pct: 50, width_pct: 60 },
        { ...NAME, id: 'outside', x_pct: -1, y_pct: Number.NaN },
      ],
    })
    assert.deepEqual(errors, {
      title: 'titleTooLong',
      code_prefix: 'prefixInvalid',
      'elements[0].color': 'colorInvalid',
      'elements[0].font_size': 'fontSizeInvalid',
      'elements[1].static_text': 'textRequired',
      'elements[2].static_text': 'textTooLong',
      'elements[3].width_pct': 'positionInvalid',
      'elements[4].x_pct': 'positionInvalid',
      'elements[4].y_pct': 'positionInvalid',
    })
  })

  it('limits the prefix to 16 letters or digits', () => {
    const errorOf = (code_prefix: string) => validateTemplate({ ...DRAFT, code_prefix })['code_prefix']
    assert.equal(errorOf('sma1'), undefined)
    assert.equal(errorOf('A'.repeat(16)), undefined)
    assert.equal(errorOf('A'.repeat(17)), 'prefixInvalid')
    assert.equal(errorOf(''), 'prefixInvalid')
  })

  it('limits the number of elements', () => {
    const elements = Array.from({ length: MAX_ELEMENTS + 1 }, (_, i) => ({ ...NAME, id: `e-${i}` }))
    assert.equal(validateTemplate({ ...DRAFT, elements })['elements'], 'tooManyElements')
    assert.deepEqual(validateTemplate({ ...DRAFT, elements: elements.slice(1) }), {})
  })

  it('finds the element a server error is about', () => {
    assert.equal(elementIndexOfField('elements[12].color'), 12)
    assert.equal(elementIndexOfField('elements'), null)
    assert.equal(elementIndexOfField('title'), null)
  })

  it('notices edits, but not a missing against an empty text', () => {
    const unlabeled = { ...DRAFT, elements: [{ ...NAME, static_text: '' }, QR] }
    assert.ok(isSameTemplate(DRAFT, unlabeled))
    assert.equal(isSameTemplate(DRAFT, { ...DRAFT, is_enabled: true }), false)
    assert.equal(isSameTemplate(DRAFT, { ...DRAFT, elements: [moveElement(NAME, 0, 0), QR] }), false)
    assert.equal(isSameTemplate(DRAFT, { ...DRAFT, elements: [NAME] }), false)
  })

  it('sends only what the server takes', () => {
    const template = {
      ...DRAFT,
      course_id: '0198f7a0-0000-7000-8000-000000000001',
      is_configured: true,
      has_background: false,
      default_layouts: LAYOUTS,
      default_grade_scale: SCALE,
    }
    assert.ok(isCertificateTemplate(template))
    assert.deepEqual(toTemplateInput(template), DRAFT)
    const { transcript_config: _, ...incomplete } = template
    assert.equal(isCertificateTemplate(incomplete), false)
  })

  it('checks a background file before the upload', () => {
    assert.equal(checkBackgroundFile({ type: 'image/png', size: 1024 }), null)
    assert.equal(checkBackgroundFile({ type: 'image/jpeg', size: MAX_BACKGROUND_BYTES }), null)
    assert.equal(checkBackgroundFile({ type: 'image/svg+xml', size: 10 }), 'type')
    assert.equal(checkBackgroundFile({ type: 'image/webp', size: 10 }), 'type')
    assert.equal(checkBackgroundFile({ type: 'image/png', size: 0 }), 'empty')
    assert.equal(checkBackgroundFile({ type: 'image/png', size: MAX_BACKGROUND_BYTES + 1 }), 'size')
  })
})

describe('grade scale and second page', () => {
  it('gives a grade the highest band it reaches, whatever the order of the rows', () => {
    const shuffled = [...SCALE].reverse()
    const letters = [100, 90, 89.99, 70, 59.99, 0].map((grade) => bandOf(grade, shuffled)?.letter)
    assert.deepEqual(letters, ['A', 'A', 'B', 'C', 'E', 'E'])
    assert.equal(bandOf(49.99, [{ min_score: 50, letter: 'L', predicate: '' }]), null)
  })

  it('names each problem by its field, as the server does', () => {
    const errors = validateTemplate({
      ...DRAFT,
      transcript_config: {
        ...DRAFT.transcript_config,
        title: 'x'.repeat(121),
        grade_scale: [
          { min_score: 90, letter: 'x'.repeat(11), predicate: 'x'.repeat(61) },
          { min_score: 90.001, letter: 'B', predicate: '' },
          { min_score: 101, letter: ' ', predicate: '' },
          { min_score: -1, letter: '', predicate: 'Kurang' },
          { min_score: Number.NaN, letter: 'E', predicate: '' },
        ],
      },
    })
    assert.deepEqual(errors, {
      'transcript_config.title': 'transcriptTitleTooLong',
      'transcript_config.grade_scale[0].letter': 'letterTooLong',
      'transcript_config.grade_scale[0].predicate': 'predicateTooLong',
      'transcript_config.grade_scale[1].min_score': 'bandScoreTaken',
      'transcript_config.grade_scale[2].min_score': 'bandScoreInvalid',
      'transcript_config.grade_scale[2].letter': 'bandBlank',
      'transcript_config.grade_scale[3].min_score': 'bandScoreInvalid',
      'transcript_config.grade_scale[4].min_score': 'bandScoreInvalid',
    })
    assert.equal(elementIndexOfField('transcript_config.grade_scale[1].min_score'), null)
  })

  it('adds rows with a minimum of their own, up to the limit', () => {
    let scale = SCALE
    while (scale.length < MAX_GRADE_BANDS) {
      scale = addBand(scale)
    }
    assert.equal(scale[5]?.min_score, 95)
    assert.equal(new Set(scale.map((band) => band.min_score)).size, MAX_GRADE_BANDS)
    assert.equal(addBand(scale).length, MAX_GRADE_BANDS)
    const tooMany = [...scale, { min_score: 1, letter: 'F', predicate: '' }]
    assert.equal(
      validateTemplate(withScale(tooMany))['transcript_config.grade_scale'],
      'tooManyBands',
    )
  })

  it('tells when low grades have no band', () => {
    assert.equal(uncoveredBelow(SCALE), null)
    assert.equal(uncoveredBelow([]), null)
    assert.equal(uncoveredBelow(sortScale(SCALE).slice(0, 3)), 70)
  })

  it('notices every change of the second page', () => {
    const config = DRAFT.transcript_config
    const changes: Partial<typeof config>[] = [
      { enabled: true },
      { mode: 'summary' },
      { title: 'Capaian' },
      { show_letter_grade: false },
      { show_predicate: false },
      { show_item_weights: false },
      { grade_scale: SCALE.slice(1) },
      { grade_scale: SCALE.map((band) => ({ ...band, predicate: 'Lulus' })) },
    ]
    for (const change of changes) {
      const changed = { ...DRAFT, transcript_config: { ...config, ...change } }
      assert.equal(isSameTemplate(DRAFT, changed), false, Object.keys(change).join())
    }
    assert.ok(isSameTemplate(DRAFT, withScale(SCALE.map((band) => ({ ...band })))))
  })

  it('sends trimmed texts and the scale in order', () => {
    const cleaned = cleanTemplateInput({
      ...withScale([
        { min_score: 0, letter: ' TL ', predicate: '' },
        { min_score: 75.004, letter: 'L', predicate: ' Lulus ' },
      ]),
      title: ' Sertifikat ',
      code_prefix: ' sma ',
    })
    assert.equal(cleaned.title, 'Sertifikat')
    assert.equal(cleaned.code_prefix, 'SMA')
    assert.deepEqual(cleaned.transcript_config, {
      ...DRAFT.transcript_config,
      grade_scale: [
        { min_score: 75, letter: 'L', predicate: 'Lulus' },
        { min_score: 0, letter: 'TL', predicate: '' },
      ],
    })
  })

  it('shows letter and predicate on the first page from the same scale', () => {
    const letter = createElement('{{final_letter}}', '', DRAFT.elements, 'landscape')
    const predicate = createElement('{{final_predicate}}', '', DRAFT.elements, 'landscape')
    assert.deepEqual([letter.id, predicate.id], ['final-letter', 'final-predicate'])
    assert.equal(usesScale(DRAFT.elements), false)
    assert.ok(usesScale([...DRAFT.elements, predicate]))

    const sample = { courseTitle: 'Fisika', date: '', band: bandOf(SAMPLE_FINAL_PERCENT, SCALE) }
    const t = (key: string): string => key
    assert.equal(sampleText({ ...letter, static_text: 'Huruf: ' }, sample, t), 'Huruf: A')
    assert.equal(sampleText(predicate, sample, t), 'Sangat Baik')
    assert.equal(
      sampleText({ ...letter, static_text: 'Huruf: ' }, { ...sample, band: null }, t),
      '',
    )
  })
})

describe('verification codes', () => {
  it('forgives case, spaces and typographic dashes', () => {
    assert.equal(formatCertificateCode('  elgo-2026-7kq2mx9d '), 'ELGO-2026-7KQ2MX9D')
    assert.equal(formatCertificateCode('ELGO – 2026 – 7KQ2 MX9D'), 'ELGO-2026-7KQ2MX9D')
  })

  it('finds the code in a pasted verification address', () => {
    assert.equal(
      formatCertificateCode('https://lms.example.org/certificates/verify/ELGO-2026-7KQ2MX9D?x=1'),
      'ELGO-2026-7KQ2MX9D',
    )
  })

  it('tells a code from other text', () => {
    assert.ok(isCertificateCode('ELGO-2026-7KQ2MX9D'))
    for (const invalid of ['ELGO-2026-7KQ2MX9', 'ELGO-2026-7KQ2MX0D', 'SAMPLE-PREVIEW', '']) {
      assert.equal(isCertificateCode(invalid), false, invalid)
    }
  })

  it('builds the public address and escapes what is not a code', () => {
    assert.equal(
      verifyCertificateRoute('ELGO-2026-7KQ2MX9D'),
      `${VERIFY_CERTIFICATE_ROUTE}/ELGO-2026-7KQ2MX9D`,
    )
    assert.equal(verifyCertificateRoute('a/b'), `${VERIFY_CERTIFICATE_ROUTE}/a%2Fb`)
  })

  it('accepts a verification result without personal identifiers', () => {
    const result = {
      code: 'ELGO-2026-7KQ2MX9D',
      status: 'valid',
      recipient_name: 'Siti Rahma',
      course_title: 'Fisika Dasar',
      institution_name: 'SMA Contoh',
      completion_date: '2026-12-20',
      issued_at: '2026-12-20T03:00:00Z',
    }
    assert.ok(isCertificateVerification(result))
    assert.equal(isCertificateVerification({ ...result, status: 'unknown' }), false)
  })
})
