import { isRecord } from '../../api/types.ts'
import {
  CERTIFICATE_ELEMENT_KEYS,
  CERTIFICATE_FONTS,
  CERTIFICATE_TEXT_ALIGNS,
} from './utils/certificateTemplate.ts'
import type {
  Certificate,
  CertificateElement,
  CertificateGradeBand,
  CertificateLayouts,
  CertificateList,
  CertificateOrientation,
  CertificateStatus,
  CertificateTemplate,
  CertificateTranscriptConfig,
  CertificateVerification,
  IssueCertificatesResponse,
  MyCourseCertificate,
} from './types.ts'

function isOneOf<T extends string>(values: readonly T[], value: unknown): value is T {
  return typeof value === 'string' && (values as readonly string[]).includes(value)
}

function isOptionalString(value: unknown): value is string | undefined {
  return value === undefined || typeof value === 'string'
}

function isOptionalNumber(value: unknown): value is number | undefined {
  return value === undefined || typeof value === 'number'
}

function isOrientation(value: unknown): value is CertificateOrientation {
  return value === 'landscape' || value === 'portrait'
}

function isCertificateStatus(value: unknown): value is CertificateStatus {
  return value === 'valid' || value === 'revoked'
}

export function isCertificateElement(value: unknown): value is CertificateElement {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    isOneOf(CERTIFICATE_ELEMENT_KEYS, value['key']) &&
    isOptionalString(value['label']) &&
    isOptionalString(value['static_text']) &&
    typeof value['x_pct'] === 'number' &&
    typeof value['y_pct'] === 'number' &&
    typeof value['width_pct'] === 'number' &&
    typeof value['height_pct'] === 'number' &&
    isOneOf(CERTIFICATE_FONTS, value['font_family']) &&
    typeof value['font_size'] === 'number' &&
    typeof value['color'] === 'string' &&
    isOneOf(CERTIFICATE_TEXT_ALIGNS, value['align']) &&
    typeof value['visible'] === 'boolean'
  )
}

function isElementList(value: unknown): value is CertificateElement[] {
  return Array.isArray(value) && value.every(isCertificateElement)
}

function isCertificateLayouts(value: unknown): value is CertificateLayouts {
  return isRecord(value) && isElementList(value['landscape']) && isElementList(value['portrait'])
}

function isGradeBand(value: unknown): value is CertificateGradeBand {
  return (
    isRecord(value) &&
    typeof value['min_score'] === 'number' &&
    typeof value['letter'] === 'string' &&
    typeof value['predicate'] === 'string'
  )
}

function isGradeScale(value: unknown): value is CertificateGradeBand[] {
  return Array.isArray(value) && value.every(isGradeBand)
}

function isTranscriptConfig(value: unknown): value is CertificateTranscriptConfig {
  return (
    isRecord(value) &&
    typeof value['enabled'] === 'boolean' &&
    (value['mode'] === 'summary' || value['mode'] === 'detailed') &&
    typeof value['title'] === 'string' &&
    typeof value['show_letter_grade'] === 'boolean' &&
    typeof value['show_predicate'] === 'boolean' &&
    typeof value['show_item_weights'] === 'boolean' &&
    isGradeScale(value['grade_scale'])
  )
}

export function isCertificateTemplate(value: unknown): value is CertificateTemplate {
  return (
    isRecord(value) &&
    typeof value['course_id'] === 'string' &&
    typeof value['is_configured'] === 'boolean' &&
    typeof value['title'] === 'string' &&
    typeof value['is_enabled'] === 'boolean' &&
    typeof value['auto_issue_on_completion'] === 'boolean' &&
    isOrientation(value['orientation']) &&
    typeof value['code_prefix'] === 'string' &&
    isElementList(value['elements']) &&
    isTranscriptConfig(value['transcript_config']) &&
    typeof value['has_background'] === 'boolean' &&
    isOptionalNumber(value['background_width']) &&
    isOptionalNumber(value['background_height']) &&
    isOptionalString(value['background_version']) &&
    isCertificateLayouts(value['default_layouts']) &&
    isGradeScale(value['default_grade_scale']) &&
    isOptionalString(value['updated_at'])
  )
}

export function isCertificate(value: unknown): value is Certificate {
  return (
    isRecord(value) &&
    typeof value['id'] === 'string' &&
    typeof value['course_id'] === 'string' &&
    typeof value['user_id'] === 'string' &&
    typeof value['code'] === 'string' &&
    isCertificateStatus(value['status']) &&
    typeof value['recipient_name'] === 'string' &&
    typeof value['course_title'] === 'string' &&
    typeof value['institution_name'] === 'string' &&
    typeof value['completion_date'] === 'string' &&
    typeof value['final_grade'] === 'string' &&
    typeof value['auto_issued'] === 'boolean' &&
    typeof value['issued_at'] === 'string' &&
    isOptionalString(value['revoked_at']) &&
    isOptionalString(value['revoke_reason']) &&
    typeof value['verification_url'] === 'string'
  )
}

export function isCertificateList(value: unknown): value is CertificateList {
  return isRecord(value) && Array.isArray(value['items']) && value['items'].every(isCertificate)
}

export function isMyCourseCertificate(value: unknown): value is MyCourseCertificate {
  return (
    isRecord(value) &&
    typeof value['course_id'] === 'string' &&
    typeof value['enabled'] === 'boolean' &&
    (value['certificate'] === undefined || isCertificate(value['certificate']))
  )
}

export function isIssueCertificatesResponse(value: unknown): value is IssueCertificatesResponse {
  return (
    isRecord(value) &&
    Array.isArray(value['items']) &&
    value['items'].every(isCertificate) &&
    typeof value['issued_count'] === 'number' &&
    typeof value['reinstated_count'] === 'number' &&
    typeof value['existing_count'] === 'number'
  )
}

export function isCertificateVerification(value: unknown): value is CertificateVerification {
  return (
    isRecord(value) &&
    typeof value['code'] === 'string' &&
    isCertificateStatus(value['status']) &&
    typeof value['recipient_name'] === 'string' &&
    typeof value['course_title'] === 'string' &&
    typeof value['institution_name'] === 'string' &&
    typeof value['completion_date'] === 'string' &&
    typeof value['issued_at'] === 'string' &&
    isOptionalString(value['revoked_at']) &&
    isOptionalString(value['revoke_reason'])
  )
}
