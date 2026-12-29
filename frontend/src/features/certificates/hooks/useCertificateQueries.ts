import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../../../core/auth/index.ts'
import { listEnrollments } from '../../courses/api.ts'
import type { Enrollment } from '../../courses/types.ts'
import * as api from '../api.ts'
import type {
  Certificate,
  CertificateList,
  CertificateTemplate,
  CertificateTemplateInput,
} from '../types.ts'

export const certificateKeys = {
  all: ['certificates'] as const,
  template: (courseId: string) => ['certificates', 'template', courseId] as const,
  background: (courseId: string, version: string) =>
    ['certificates', 'background', courseId, version] as const,
  course: (courseId: string) => ['certificates', 'course', courseId] as const,
  students: (courseId: string) => ['certificates', 'students', courseId] as const,
  mine: (viewerId: string | null) => ['certificates', 'mine', viewerId] as const,
  mineInCourse: (courseId: string, viewerId: string | null) =>
    ['certificates', 'mine', viewerId, courseId] as const,
  verification: (code: string) => ['certificates', 'verification', code] as const,
}

function useViewerId(): string | null {
  return useAuthStore((state) =>
    state.status === 'authenticated' ? (state.user?.id ?? null) : null,
  )
}

export function useCertificateTemplateQuery(courseId: string) {
  return useQuery({
    queryKey: certificateKeys.template(courseId),
    queryFn: ({ signal }) => api.getCertificateTemplate(courseId, signal),
  })
}

/** The background image, read with the access token, which an <img> cannot send. */
export function useCertificateBackgroundQuery(courseId: string, version: string | undefined) {
  return useQuery({
    queryKey: certificateKeys.background(courseId, version ?? ''),
    queryFn: ({ signal }) => api.getCertificateBackground(courseId, version ?? '', signal),
    enabled: version !== undefined,
    staleTime: Number.POSITIVE_INFINITY,
  })
}

export function useCertificateTemplateMutations(courseId: string) {
  const client = useQueryClient()
  const store = (template: CertificateTemplate): void => {
    client.setQueryData<CertificateTemplate>(certificateKeys.template(courseId), template)
  }

  const save = useMutation({
    mutationFn: (input: CertificateTemplateInput) => api.updateCertificateTemplate(courseId, input),
    onSuccess: async (template) => {
      store(template)
      // Whether the course issues certificates is part of the viewer's own status.
      await client.invalidateQueries({ queryKey: ['certificates', 'mine'] })
    },
  })

  const uploadBackground = useMutation({
    mutationFn: (file: File) => api.uploadCertificateBackground(courseId, file),
    onSuccess: store,
  })

  const removeBackground = useMutation({
    mutationFn: () => api.deleteCertificateBackground(courseId),
    onSuccess: () =>
      client.invalidateQueries({ queryKey: certificateKeys.template(courseId), exact: true }),
  })

  return { save, uploadBackground, removeBackground }
}

export function useCourseCertificatesQuery(courseId: string) {
  return useQuery({
    queryKey: certificateKeys.course(courseId),
    queryFn: ({ signal }) => api.listCourseCertificates(courseId, signal),
  })
}

export function useCourseCertificateMutations(courseId: string) {
  const client = useQueryClient()
  const refresh = async (): Promise<void> => {
    await Promise.all([
      client.invalidateQueries({ queryKey: certificateKeys.course(courseId) }),
      client.invalidateQueries({ queryKey: ['certificates', 'mine'] }),
    ])
  }
  const replace = async (changed: Certificate): Promise<void> => {
    client.setQueryData<CertificateList>(certificateKeys.course(courseId), (current) =>
      current === undefined
        ? current
        : {
            ...current,
            items: current.items.map((item) => (item.id === changed.id ? changed : item)),
          },
    )
    await refresh()
  }

  const issue = useMutation({
    mutationFn: (userIds: readonly string[]) => api.issueCourseCertificates(courseId, userIds),
    // Also after a failure: earlier batches of a large selection are issued.
    onSettled: refresh,
  })
  const revoke = useMutation({
    mutationFn: ({ id, reason }: { readonly id: string; readonly reason: string }) =>
      api.revokeCertificate(id, reason),
    onSuccess: replace,
  })
  const reinstate = useMutation({
    mutationFn: (id: string) => api.reinstateCertificate(id),
    onSuccess: replace,
  })
  return { issue, revoke, reinstate }
}

const STUDENTS_PAGE_SIZE = 100

/** Every student of the course; the certificate picker searches and selects among all of them. */
async function listAllStudents(courseId: string, signal: AbortSignal): Promise<Enrollment[]> {
  const students: Enrollment[] = []
  for (let offset = 0; ; offset += STUDENTS_PAGE_SIZE) {
    const page = await listEnrollments(courseId, { limit: STUDENTS_PAGE_SIZE, offset }, signal)
    students.push(...page.items.filter((item) => item.role_slug === 'student'))
    if (page.items.length === 0 || offset + STUDENTS_PAGE_SIZE >= page.total) {
      return students
    }
  }
}

export function useCourseStudentsQuery(courseId: string) {
  return useQuery({
    queryKey: certificateKeys.students(courseId),
    queryFn: ({ signal }) => listAllStudents(courseId, signal),
    // Enrolments change elsewhere, so the picker reads them when it opens.
    staleTime: 0,
  })
}

export function useMyCertificatesQuery() {
  const viewerId = useViewerId()
  return useQuery({
    queryKey: certificateKeys.mine(viewerId),
    queryFn: ({ signal }) => api.listMyCertificates(signal),
    enabled: viewerId !== null,
  })
}

export function useMyCourseCertificateQuery(courseId: string, enabled: boolean) {
  const viewerId = useViewerId()
  return useQuery({
    queryKey: certificateKeys.mineInCourse(courseId, viewerId),
    queryFn: ({ signal }) => api.getMyCourseCertificate(courseId, signal),
    enabled: enabled && viewerId !== null,
  })
}

/** Always asks the server: a certificate can be revoked at any time. */
export function useCertificateVerificationQuery(code: string) {
  return useQuery({
    queryKey: certificateKeys.verification(code),
    queryFn: ({ signal }) => api.verifyCertificate(code, signal),
    enabled: code !== '',
    staleTime: 0,
    gcTime: 0,
    retry: false,
  })
}
