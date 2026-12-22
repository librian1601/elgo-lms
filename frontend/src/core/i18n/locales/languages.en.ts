import type { LanguagesTranslationDictionary } from './languages.id.ts'

export const languagesEnMessages: LanguagesTranslationDictionary = {
  'admin.navLanguages': 'Languages',
  'admin.general.manageLanguagesLink': 'Manage language packs',

  'admin.languages.title': 'Language Packs',
  'admin.languages.subtitle':
    'Manage dynamic UI languages, export full JSON templates or missing-key deltas for AI translation, and import them live without rebuilding the server.',
  'admin.languages.catalogInfo': '{count} UI strings in the current system catalog',
  'admin.languages.importAction': 'Import Language (.json)',
  'admin.languages.loading': 'Loading language packs…',
  'admin.languages.loadError': 'Could not load language packs.',
  'admin.languages.colLanguage': 'Language',
  'admin.languages.colDirection': 'Direction',
  'admin.languages.colCoverage': 'Translation coverage',
  'admin.languages.colStatus': 'Status',
  'admin.languages.colActions': 'Actions',
  'admin.languages.builtinBadge': 'Built-in',
  'admin.languages.defaultBadge': 'Site default',
  'admin.languages.directionLtr': 'LTR',
  'admin.languages.directionRtl': 'RTL',
  'admin.languages.coverageRatio': '{translated} / {total} · {percent}%',
  'admin.languages.coverageComplete': 'Complete · 100%',
  'admin.languages.missingKeysNote': '{count} new strings untranslated',
  'admin.languages.downloadTemplate': 'Download JSON Template',
  'admin.languages.downloadDelta': 'Download New Strings (Delta)',
  'admin.languages.downloadFull': 'Download Full JSON',
  'admin.languages.deltaUpToDate': 'All strings in the current catalog are already translated for this language.',
  'admin.languages.enableAction': 'Enable',
  'admin.languages.disableAction': 'Disable',
  'admin.languages.deleteAction': 'Delete',
  'admin.languages.toggleDefaultTooltip': 'The active site default language cannot be disabled.',
  'admin.languages.deleteDefaultTooltip': 'The active site default language cannot be deleted.',
  'admin.languages.toggleSuccessEnabled': 'Enabled language "{name}".',
  'admin.languages.toggleSuccessDisabled': 'Disabled language "{name}".',
  'admin.languages.deleteSuccess': 'Deleted language pack "{name}".',
  'admin.languages.downloadSuccess': 'Downloaded "{filename}".',
  'admin.languages.actionError': 'Could not update language pack.',
  'admin.languages.conflictDefaultError':
    'This language is currently set as the site default. Switch the default language in General Settings first.',
  'admin.languages.deleteDialogTitle': 'Delete language pack?',
  'admin.languages.deleteDialogBody':
    'Language pack "{name}" ({code}) will be permanently deleted. Users or courses that selected it will safely fall back to the site default language.',
  'admin.languages.deleteConfirm': 'Delete language',

  'admin.languages.import.title': 'Import Language Pack',
  'admin.languages.import.desc':
    'Upload a translated JSON file (full template or missing-key delta). {placeholder} tokens are automatically verified before saving.',
  'admin.languages.import.backToList': 'Back to Language Packs',
  'admin.languages.import.guideTitle': 'Quick AI translation workflow',
  'admin.languages.import.guideStep1':
    'Download a JSON template (or Missing Strings Delta to update an existing language).',
  'admin.languages.import.guideStep2':
    'Copy the AI instruction prompt below and attach the JSON file to your preferred AI assistant.',
  'admin.languages.import.guideStep3':
    'Upload the translated JSON here, review coverage & placeholder checks, and save.',
  'admin.languages.import.copyPrompt': 'Copy AI translation prompt',
  'admin.languages.import.promptCopied': 'AI prompt copied to clipboard',
  'admin.languages.import.downloadTemplateId': 'Indonesian template (id)',
  'admin.languages.import.downloadTemplateEn': 'English template (en)',

  'admin.languages.import.fileSection': 'Translation JSON file',
  'admin.languages.import.fileLabel': 'Language pack file (.json)',
  'admin.languages.import.filePrompt': 'Drag a language pack JSON file here, or browse your files.',
  'admin.languages.import.fileChoose': 'Choose .json file',
  'admin.languages.import.fileHint': 'UTF-8 JSON format, up to 2 MiB and 10,000 keys.',
  'admin.languages.import.selectedFile': 'Selected file: {name} ({size})',
  'admin.languages.import.chooseAnother': 'Choose another file',

  'admin.languages.import.errTooLarge': 'File exceeds the 2 MiB size limit.',
  'admin.languages.import.errInvalidJson': 'File is not valid JSON. Ensure the AI output contains raw JSON only.',
  'admin.languages.import.errMissingMessages': 'Missing "messages" object in the JSON file.',
  'admin.languages.import.errTooManyKeys': 'Key count exceeds the 10,000-key limit per pack.',
  'admin.languages.import.errNonString':
    'Every value in "messages" must be a string. Invalid keys: {keys}.',
  'admin.languages.import.errNoValidKeys':
    'No valid translation keys remain to import.',
  'admin.languages.import.errInvalidCode':
    'Language code must be lowercase BCP-47 (2–3 letters with optional regional subtag: ar, ja, zh-cn).',
  'admin.languages.import.errBuiltinCode':
    'Built-in codes "id" and "en" cannot be overwritten. Use another locale code.',
  'admin.languages.import.errNameRequired': 'Language display name is required.',
  'admin.languages.import.errNativeNameRequired': 'Native language name is required.',
  'admin.languages.import.errInvalidBcp47': 'Invalid BCP-47 tag (format: id-ID, en-US, ar-SA).',
  'admin.languages.import.saveError': 'Could not save language pack.',

  'admin.languages.import.metaSection': 'Metadata & import mode',
  'admin.languages.import.codeLabel': 'Language code (lowercase BCP-47)',
  'admin.languages.import.codePlaceholder': 'ar, ja, zh-cn',
  'admin.languages.import.codeHint': 'ISO/BCP-47 code (ar, ja, zh-cn). Arabic, Hebrew, Persian, and Urdu auto-detect RTL.',
  'admin.languages.import.nameLabel': 'Language name (English/common)',
  'admin.languages.import.namePlaceholder': 'Enter language name…',
  'admin.languages.import.nativeNameLabel': 'Native name',
  'admin.languages.import.nativeNamePlaceholder': 'Enter native language name…',
  'admin.languages.import.bcp47Label': 'BCP-47 tag (Intl date & number formatting)',
  'admin.languages.import.bcp47Placeholder': 'ar-SA, ja-JP, id-ID',
  'admin.languages.import.dirLabel': 'UI text direction',
  'admin.languages.import.dirLtr': 'Left to right (LTR)',
  'admin.languages.import.dirRtl': 'Right to left (RTL)',
  'admin.languages.import.modeLegend': 'Import storage mode',
  'admin.languages.import.modeMerge': 'Merge with existing (Merge)',
  'admin.languages.import.modeMergeHint':
    'Adds or updates keys from this file while preserving existing translations. Ideal for delta imports.',
  'admin.languages.import.modeReplace': 'Replace all (Replace)',
  'admin.languages.import.modeReplaceHint':
    'Replaces the entire message dictionary of this language pack with the uploaded file.',
  'admin.languages.import.enableLabel': 'Enable this language immediately for users & courses',

  'admin.languages.import.previewSection': 'Preview & translation validation',
  'admin.languages.import.metricCoverage': 'Coverage',
  'admin.languages.import.metricTranslated': 'Translated',
  'admin.languages.import.metricMissing': 'Missing (fallback ID)',
  'admin.languages.import.metricUnknown': 'Unknown keys ignored',
  'admin.languages.import.metricPlaceholderErrors': 'Placeholder issues',
  'admin.languages.import.placeholderWarningTitle':
    'Found {count} keys with missing or altered {placeholder} tokens',
  'admin.languages.import.placeholderWarningBody':
    'AI tools occasionally translate variable names inside curly braces ({...}). Review the list below or skip broken keys so UI interpolation stays safe.',
  'admin.languages.import.skipBrokenLabel':
    'Skip keys with broken placeholders on import (recommended — falls back safely to default text)',
  'admin.languages.import.colKey': 'Key',
  'admin.languages.import.colExpected': 'Expected placeholders',
  'admin.languages.import.colFound': 'Found in file',
  'admin.languages.import.colTranslation': 'Translated excerpt',
  'admin.languages.import.submitAction': 'Import & Save Language',
  'admin.languages.import.submitting': 'Saving language pack…',
  'admin.languages.import.keysToSend': '{count} keys ready to save ({mode})',
}
