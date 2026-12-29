import { apiDownload, apiRequest } from '../../api/client.ts'
import type { DownloadedFile } from '../../api/client.ts'
import { isEmptyPayload } from '../../api/types.ts'
import {
  isCertificate,
  isCertificateList,
  isCertificateTemplate,
  isCertificateVerification,
  isIssueCertificatesResponse,
  isMyCourseCertificate,
} from './guards.ts'
import type {
  Certificate,
  CertificateList,
  CertificateTemplate,
  CertificateTemplateInput,
  CertificateVerification,
  MyCourseCertificate,
} from './types.ts'
import { MAX_ISSUE_BATCH } from './utils/certificateTemplate.ts'

function templatePath(courseId: string): string {
  return `/api/v1/courses/${encodeURIComponent(courseId)}/certificate/template`
}

function certificatesPath(courseId: string): string {
  return `/api/v1/courses/${encodeURIComponent(courseId)}/certificates`
}

function certificatePath(certificateId: string): string {
  return `/api/v1/certificates/${encodeURIComponent(certificateId)}`
}

export function getCertificateTemplate(
  courseId: string,
  signal?: AbortSignal,
): Promise<CertificateTemplate> {
  return apiRequest(templatePath(courseId), {
    auth: true,
    signal,
    validate: isCertificateTemplate,
  })
}

export function updateCertificateTemplate(
  courseId: string,
  input: CertificateTemplateInput,
): Promise<CertificateTemplate> {
  return apiRequest(templatePath(courseId), {
    method: 'PUT',
    auth: true,
    jsonBody: input,
    validate: isCertificateTemplate,
  })
}

export function uploadCertificateBackground(
  courseId: string,
  file: File,
): Promise<CertificateTemplate> {
  const body = new FormData()
  body.set('file', file)
  return apiRequest(`${templatePath(courseId)}/background`, {
    method: 'POST',
    auth: true,
    body,
    validate: isCertificateTemplate,
  })
}

export async function deleteCertificateBackground(courseId: string): Promise<void> {
  await apiRequest<undefined>(`${templatePath(courseId)}/background`, {
    method: 'DELETE',
    auth: true,
    validate: isEmptyPayload,
  })
}

/** `version` changes with every upload, so a replaced image is never read from the cache. */
export async function getCertificateBackground(
  courseId: string,
  version: string,
  signal?: AbortSignal,
): Promise<Blob> {
  const query = new URLSearchParams({ v: version })
  const file = await apiDownload(`${templatePath(courseId)}/background?${query.toString()}`, {
    accept: 'image/png, image/jpeg',
    signal,
  })
  return file.blob
}

export function previewCertificatePdf(
  courseId: string,
  input: CertificateTemplateInput,
): Promise<DownloadedFile> {
  return apiDownload(`${templatePath(courseId)}/preview-pdf`, {
    accept: 'application/pdf',
    method: 'POST',
    jsonBody: input,
  })
}

export function listCourseCertificates(
  courseId: string,
  signal?: AbortSignal,
): Promise<CertificateList> {
  return apiRequest(certificatesPath(courseId), {
    auth: true,
    signal,
    validate: isCertificateList,
  })
}

export interface IssueSummary {
  readonly issued: number
  readonly reinstated: number
  readonly existing: number
}

/**
 * Issues certificates in the batches the server accepts. Issuing is idempotent,
 * so after a failure half way the same selection can simply be sent again.
 */
export async function issueCourseCertificates(
  courseId: string,
  userIds: readonly string[],
): Promise<IssueSummary> {
  const summary = { issued: 0, reinstated: 0, existing: 0 }
  for (let start = 0; start < userIds.length; start += MAX_ISSUE_BATCH) {
    const result = await apiRequest(`${certificatesPath(courseId)}/issue`, {
      method: 'POST',
      auth: true,
      jsonBody: { user_ids: userIds.slice(start, start + MAX_ISSUE_BATCH) },
      validate: isIssueCertificatesResponse,
    })
    summary.issued += result.issued_count
    summary.reinstated += result.reinstated_count
    summary.existing += result.existing_count
  }
  return summary
}

export function revokeCertificate(certificateId: string, reason: string): Promise<Certificate> {
  return apiRequest(`${certificatePath(certificateId)}/revoke`, {
    method: 'POST',
    auth: true,
    jsonBody: { reason },
    validate: isCertificate,
  })
}

export function reinstateCertificate(certificateId: string): Promise<Certificate> {
  return apiRequest(`${certificatePath(certificateId)}/reinstate`, {
    method: 'POST',
    auth: true,
    validate: isCertificate,
  })
}

export function getMyCourseCertificate(
  courseId: string,
  signal?: AbortSignal,
): Promise<MyCourseCertificate> {
  return apiRequest(`/api/v1/courses/${encodeURIComponent(courseId)}/certificate/me`, {
    auth: true,
    signal,
    validate: isMyCourseCertificate,
  })
}

export function listMyCertificates(signal?: AbortSignal): Promise<CertificateList> {
  return apiRequest('/api/v1/certificates/me', {
    auth: true,
    signal,
    validate: isCertificateList,
  })
}

export function downloadCertificate(certificateId: string): Promise<DownloadedFile> {
  return apiDownload(`${certificatePath(certificateId)}/download`, { accept: 'application/pdf' })
}

/** Public: sent without a token even when somebody is signed in. */
export function verifyCertificate(
  code: string,
  signal?: AbortSignal,
): Promise<CertificateVerification> {
  return apiRequest(`/api/v1/certificates/verify/${encodeURIComponent(code)}`, {
    signal,
    validate: isCertificateVerification,
  })
}
