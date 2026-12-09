import { LogIn } from 'lucide-react'
import { useId, useState } from 'react'
import type { FormEvent } from 'react'
import { Link, useLocation } from 'react-router'
import { Button, buttonClassName, Input } from '../../../components/ui/index.ts'
import { useAuthStore } from '../../../core/auth/index.ts'
import { useIsEnrolled } from '../hooks/useCoursePermissions.ts'
import { useEnrollmentMutations } from '../hooks/useEnrollmentQueries.ts'
import type { Course } from '../types.ts'
import { focusFirstInvalid, NO_FIELD_ERRORS, toFormError } from '../utils/format.ts'
import type { FormError } from '../utils/format.ts'
import { ErrorNotice } from './Feedback.tsx'

const ENROL_ERRORS: Readonly<Record<number, string>> = {
  400: 'Pendaftaran belum berhasil. Periksa kunci pendaftaran.',
  403: 'Pendaftaran mandiri untuk kelas ini sedang ditutup.',
  409: 'Pendaftaran tidak dapat diproses. Muat ulang halaman lalu coba lagi.',
}

const ENROL_ERROR_CODES: Readonly<Record<string, string>> = {
  already_enrolled:
    'Anda sudah pernah terdaftar di kelas ini. Jika status Anda ditangguhkan, hubungi pengajar.',
  course_full: 'Kuota kelas ini sudah penuh. Hubungi pengajar bila Anda tetap perlu bergabung.',
  rate_limited: 'Terlalu banyak percobaan pendaftaran. Tunggu sekitar satu menit lalu coba lagi.',
}

export function SelfEnrolPanel({ course }: { readonly course: Course }) {
  const location = useLocation()
  const formId = useId()
  const isSignedIn = useAuthStore((state) => state.status === 'authenticated')
  const isEnrolled = useIsEnrolled(course.id)
  const { selfEnrol } = useEnrollmentMutations(course.id)
  const [key, setKey] = useState('')
  const [error, setError] = useState<FormError | null>(null)

  if (selfEnrol.isSuccess) {
    return (
      <p role="status" className="text-sm font-medium text-success-foreground">
        Anda sudah terdaftar di kelas ini.
      </p>
    )
  }

  if (course.status !== 'published' || !course.self_enrol_enabled || isEnrolled) {
    return null
  }

  const fieldErrors = error?.fields ?? NO_FIELD_ERRORS

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setError(null)
    try {
      await selfEnrol.mutateAsync(course.has_enrollment_key ? { enrollment_key: key } : {})
    } catch (cause: unknown) {
      setError(toFormError(cause, ENROL_ERRORS, ENROL_ERROR_CODES))
      focusFirstInvalid(formId)
    }
  }

  return (
    <section
      aria-labelledby="self-enrol-heading"
      className="space-y-3 border-y border-border py-4"
    >
      <div className="space-y-0.5">
        <h2 id="self-enrol-heading" className="text-sm font-semibold text-foreground">
          Pendaftaran mandiri dibuka
        </h2>
        <p className="text-sm text-text-muted">
          {course.has_enrollment_key
            ? 'Anda memerlukan kunci pendaftaran dari pengajar.'
            : 'Daftar untuk mengikuti kelas ini sebagai peserta didik.'}
        </p>
      </div>

      {error !== null && <ErrorNotice message={error.message} />}

      {isSignedIn ? (
        <form
          id={formId}
          noValidate
          onSubmit={(event) => void submit(event)}
          className="flex flex-col gap-3 sm:flex-row sm:items-start"
        >
          {course.has_enrollment_key && (
            <div className="sm:w-72">
              <Input
                aria-label="Kunci pendaftaran"
                name="enrollment_key"
                value={key}
                onChange={(event) => setKey(event.target.value)}
                placeholder="Kunci pendaftaran…"
                error={fieldErrors['enrollment_key']}
                maxLength={128}
                autoComplete="off"
                spellCheck={false}
              />
            </div>
          )}
          <Button type="submit" variant="primary" loading={selfEnrol.isPending}>
            {selfEnrol.isPending ? 'Mendaftar…' : 'Daftar Mandiri'}
          </Button>
        </form>
      ) : (
        <Link to="/login" state={{ from: location }} className={buttonClassName('primary')}>
          <LogIn className="h-4 w-4" aria-hidden="true" />
          <span>Masuk untuk Mendaftar</span>
        </Link>
      )}
    </section>
  )
}
