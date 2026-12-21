import type {
  AttemptOption,
  Question,
  QuestionExportFormat,
  QuestionImportFormat,
  QuestionImportMcqMapping,
  QuestionImportPreviewResponse,
} from '../types.ts'

export const MAX_QUESTION_IMPORT_BYTES = 5 * 1024 * 1024

export const QUESTION_IMPORT_FORMATS: readonly QuestionImportFormat[] = [
  'elgo_xml',
  'gift',
  'aiken',
  'blackboard',
  'missing_word',
]

export const QUESTION_EXPORT_FORMATS: readonly QuestionExportFormat[] = [
  'elgo_xml',
  'gift',
  'aiken',
  'xhtml',
]

/** Standard first: it keeps the file's right answers. */
export const QUESTION_IMPORT_MCQ_MAPPINGS: readonly QuestionImportMcqMapping[] = [
  'standard',
  'weighted_desc',
  'weighted_asc',
]

export type QuestionImportFileError = 'empty' | 'too_large' | 'invalid_extension'

const ALLOWED_EXTENSIONS_BY_FORMAT: Readonly<Record<QuestionImportFormat, readonly string[]>> = {
  aiken: ['.txt'],
  blackboard: ['.txt', '.xml', '.dat', '.zip'],
  gift: ['.gift', '.txt'],
  elgo_xml: ['.xml'],
  missing_word: ['.txt', '.gift'],
}

/** Reports whether the format supports embedded category declarations in UI. */
export function formatSupportsFileCategories(format: QuestionImportFormat): boolean {
  return format === 'gift' || format === 'elgo_xml'
}

/** File picker `accept` attribute tuned for the selected import format. */
export function acceptForImportFormat(format: QuestionImportFormat): string {
  return ALLOWED_EXTENSIONS_BY_FORMAT[format].join(',')
}

/** Validates file size (<= 5 MiB) and extension for the selected import format. */
export function validateQuestionImportFile(
  file: { readonly name: string; readonly size: number },
  format: QuestionImportFormat,
): QuestionImportFileError | null {
  if (file.size <= 0) {
    return 'empty'
  }
  if (file.size > MAX_QUESTION_IMPORT_BYTES) {
    return 'too_large'
  }
  const lower = file.name.trim().toLowerCase()
  const allowed = ALLOWED_EXTENSIONS_BY_FORMAT[format]
  if (!allowed.some((ext) => lower.endsWith(ext))) {
    return 'invalid_extension'
  }
  return null
}

/** Counts preview items that will be created when the user executes the import. */
export function importableItemCount(preview: QuestionImportPreviewResponse): number {
  return preview.valid_items + preview.warning_items
}

/** Short canonical syntax sample for each import format. */
export function formatExampleSnippet(format: QuestionImportFormat): string {
  switch (format) {
    case 'aiken':
      return [
        'Apa ibu kota Indonesia?',
        'A. Bandung',
        'B. Jakarta',
        'C. Surabaya',
        'ANSWER: B',
        '',
        'Rekan kerja meminta bantuan saat Anda sibuk. Sikap Anda?',
        'A. Menolak dengan sopan',
        'B. Membantu setelah tugas selesai',
        'C. Mengabaikan',
        'ANSWER: A=3, B=5, C=1',
      ].join('\n')
    case 'blackboard':
      return [
        'MC\tBerapa 2 + 2?\t3\tincorrect\t4\tcorrect\t5\tincorrect',
        'TF\tBumi mengelilingi Matahari.\ttrue',
        'FIB\tRumus kimia air?\tH2O\th2o',
        'ESS\tJelaskan proses fotosintesis.',
      ].join('\n')
    case 'gift':
      return [
        '$CATEGORY: Sains/Fisika',
        '',
        '::Gaya::Satuan SI untuk gaya adalah {=Newton ~Joule ~Watt ####F = m * a}',
        '',
        '::BenarSalah::Cahaya lebih cepat dari suara. {TRUE}',
        '',
        '::Esai::Jelaskan hukum Newton II. {}',
      ].join('\n')
    case 'elgo_xml':
      return [
        '<?xml version="1.0" encoding="UTF-8"?>',
        '<elgoquiz version="1">',
        '  <question type="category"><category><text>Matematika/Aljabar</text></category></question>',
        '  <question type="mcq">',
        '    <prompt>&lt;p&gt;Jika 2x = 10, nilai x adalah?&lt;/p&gt;</prompt>',
        '    <default_points>2</default_points>',
        '    <options>',
        '      <option id="o1" correct="true">5</option>',
        '      <option id="o2" correct="false">4</option>',
        '    </options>',
        '  </question>',
        '</elgoquiz>',
      ].join('\n')
    case 'missing_word':
      return [
        'Ibu kota Indonesia adalah {=Jakarta ~Bandung ~Surabaya}.',
        '',
        'Air mendidih pada suhu {=100 =seratus} derajat Celsius.',
      ].join('\n')
  }
}

/** Formats a byte count concisely for file selection banners. */
export function formatBytesCompact(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)} KiB`
  }
  return `${(bytes / (1024 * 1024)).toFixed(2)} MiB`
}

/** Fallback filename when the server does not send Content-Disposition. */
export function fallbackExportFilename(
  format: QuestionExportFormat,
  includeAnswers: boolean,
): string {
  switch (format) {
    case 'aiken':
      return 'question-bank-aiken.txt'
    case 'gift':
      return 'question-bank-gift.gift.txt'
    case 'elgo_xml':
      return 'question-bank-elgo.xml'
    case 'xhtml':
      return includeAnswers ? 'question-bank-answer-key.xhtml' : 'question-bank.xhtml'
  }
}

/** Extracts the set of correct option IDs for mcq and multi_select questions. */
export function correctOptionIdSet(question: Question): ReadonlySet<string> {
  if (question.kind === 'mcq' && question.payload.correct_option_id !== undefined) {
    return new Set([question.payload.correct_option_id])
  }
  if (question.kind === 'multi_select' && question.payload.correct_option_ids !== undefined) {
    return new Set(question.payload.correct_option_ids)
  }
  return new Set()
}

/** One import preview row's options, keyed for display, with their weights when the item is weighted. */
export function importPreviewOptions(
  item: {
    readonly item_number: number
    readonly options_preview?: readonly string[]
    readonly option_weights?: readonly number[]
  },
  prefix: string,
): { readonly options: AttemptOption[]; readonly weights?: ReadonlyMap<string, number> } {
  const options = (item.options_preview ?? []).map((text, index) => ({
    id: `${prefix}-${item.item_number}-${index}`,
    text,
  }))
  const weights = item.option_weights
  if (weights === undefined || weights.length !== options.length) {
    return { options }
  }
  return {
    options,
    weights: new Map(options.map((option, index) => [option.id, weights[index] ?? 0])),
  }
}
