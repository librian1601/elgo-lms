import type { LegalTranslationDictionary } from './legal.id.ts'

export const legalEnMessages: LegalTranslationDictionary = {
  'legal.linksAria': 'Legal pages',
  'legal.privacyLabel': 'Privacy Policy',
  'legal.termsLabel': 'Terms of Service',
  'legal.loading': 'Loading document…',
  'legal.loadError': 'Could not load this legal document.',
  'legal.lastUpdated': 'Last updated {date}',

  'admin.legal.title': 'Legal Pages',
  'admin.legal.description':
    'Manage the Privacy Policy and Terms of Service linked from public pages, sign-in, and registration.',
  'admin.legal.loading': 'Loading legal pages…',
  'admin.legal.loadError': 'Could not load legal pages.',
  'admin.legal.saved': 'Legal page saved.',
  'admin.legal.validationError': 'Review the title and content in both languages before saving.',
  'admin.legal.documentTabsAria': 'Choose legal document',
  'admin.legal.languageTabsAria': 'Choose document language',
  'admin.legal.langId': 'Indonesian',
  'admin.legal.langEn': 'English',
  'admin.legal.openPublicPage': 'Open public page',
  'admin.legal.titleIdLabel': 'Title (Indonesian)',
  'admin.legal.titleEnLabel': 'Title (English)',
  'admin.legal.contentIdLabel': 'Document content (Indonesian)',
  'admin.legal.contentEnLabel': 'Document content (English)',
  'admin.legal.contentPlaceholder': 'Write the policy or terms content here…',
  'admin.legal.sanitizeHint':
    'HTML content is automatically sanitized on the server when saved to strip unsafe scripts.',
  'admin.legal.errTitleRequired': 'Document title is required.',
  'admin.legal.errTitleTooLong': 'Title may be at most 200 characters.',
  'admin.legal.errContentRequired': 'Document content cannot be empty.',
}
