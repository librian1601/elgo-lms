import { readFile } from 'node:fs/promises'
import { expect, test } from '@playwright/test'
import type { Download } from '@playwright/test'
import { E2eApiClient } from './helpers/api.ts'
import { loginToDashboard } from './helpers/auth.ts'
import { E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD, uniqueToken } from './helpers/env.ts'
import { attachPageErrorGuard } from './helpers/pageErrors.ts'

async function expectPdf(download: Download, pages: number): Promise<void> {
  expect(download.suggestedFilename()).toMatch(/\.pdf$/)
  const content = (await readFile(await download.path())).toString('latin1')
  expect(content.slice(0, 5)).toBe('%PDF-')
  expect(content.split('/Type /Page\n').length - 1).toBe(pages)
}

test.describe('E-certificates and public verification', () => {
  test('designs a template, issues on completion, verifies publicly, and revokes', async ({
    browser,
    page: teacherPage,
    request,
  }) => {
    const slug = uniqueToken('cert')
    const password = 'E2ePass!2026'
    const revokeReason = `Nilai dikoreksi ${slug}`

    // Fixture: a course whose only required activity the student marks as done.
    const adminApi = await E2eApiClient.login(request, E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD)
    const category = await adminApi.createCategory({
      name: `Sertifikasi ${slug}`,
      slug,
      is_visible: true,
    })
    const courseTitle = `Literasi Data ${slug}`
    const course = await adminApi.createCourse({
      category_id: category.id,
      title: courseTitle,
      short_name: slug,
      code: slug.toUpperCase(),
      completion_enabled: true,
      self_enrol_enabled: false,
    })
    await adminApi.publishCourse(course.id)
    const section = await adminApi.createSection(course.id, {
      title: 'Pertemuan 1',
      is_visible: true,
    })
    const activity = await adminApi.createActivity(course.id, section.id, {
      kind: 'page',
      title: `Bacaan ${slug}`,
      is_visible: true,
      content_format: 'markdown',
      body: 'Materi bacaan.',
    })
    await adminApi.setCompletionRule(activity.id, { mode: 'manual' })
    const teacher = await adminApi.createUser({
      username: `t_${slug}`,
      email: `t_${slug}@e2e.example.test`,
      first_name: 'Rina',
      last_name: 'Pengajar',
      password,
      role_slug: 'teacher',
    })
    const student = await adminApi.createUser({
      username: `s_${slug}`,
      email: `s_${slug}@e2e.example.test`,
      first_name: 'Fajar',
      last_name: 'Peserta',
      password,
      role_slug: 'student',
    })
    await adminApi.enrolUser(course.id, { user_id: teacher.id, role_slug: 'teacher' })
    await adminApi.enrolUser(course.id, { user_id: student.id, role_slug: 'student' })

    // 1. The teacher is told that certificates are off and goes to the template.
    const teacherGuard = attachPageErrorGuard(teacherPage)
    await loginToDashboard(teacherPage, { login: teacher.username, password })
    await teacherPage.goto(`/courses/${course.id}`)
    await teacherPage.getByRole('link', { name: 'Sertifikat', exact: true }).click()
    await teacherPage.getByRole('link', { name: 'Atur template' }).click()

    // 2. Drag the student name on the canvas; the inspector follows.
    const nameOnCanvas = teacherPage.getByRole('button', { name: /^Nama peserta, posisi/ })
    await nameOnCanvas.scrollIntoViewIfNeeded()
    const box = await nameOnCanvas.boundingBox()
    if (box === null) {
      throw new Error('The student name is not on the canvas')
    }
    const grip = { x: box.x + box.width / 2, y: box.y + 8 }
    await teacherPage.mouse.move(grip.x, grip.y)
    await teacherPage.mouse.down()
    await teacherPage.mouse.move(grip.x + 5, grip.y + 10, { steps: 3 })
    await teacherPage.mouse.move(grip.x + 5, grip.y + 24, { steps: 3 })
    await teacherPage.mouse.up()
    const positionY = teacherPage.getByLabel('Posisi Y (%)')
    await expect(positionY).not.toHaveValue('33')

    // Exact values, by the field and by the keyboard.
    await positionY.fill('34,5')
    await positionY.blur()
    await expect(positionY).toHaveValue('34.5')
    await nameOnCanvas.focus()
    await nameOnCanvas.press('ArrowDown')
    await expect(positionY).toHaveValue('35')

    // 3. Leaving with unsaved changes asks first.
    await teacherPage.getByRole('link', { name: 'Sertifikat Terbit' }).click()
    await teacherPage.getByRole('dialog').getByRole('button', { name: 'Tetap di halaman' }).click()

    // 4. The preview is the real PDF of the unsaved draft; then save.
    const [preview] = await Promise.all([
      teacherPage.waitForEvent('download'),
      teacherPage.getByRole('button', { name: 'Pratinjau PDF' }).click(),
    ])
    await expectPdf(preview, 1)
    await teacherPage.getByLabel('Aktifkan sertifikat').check()
    await teacherPage.getByRole('button', { name: 'Simpan Template' }).click()
    await expect(teacherPage.getByText('Template sertifikat tersimpan.')).toBeVisible()
    await teacherPage.reload()
    await expect(teacherPage.getByLabel('Aktifkan sertifikat')).toBeChecked()

    // The second page is a change of its own: it is previewed and saved, and a
    // scale with a repeated minimum is refused before anything is sent.
    await expect(teacherPage.getByLabel('Judul lembar kedua')).toHaveCount(0)
    await teacherPage.getByLabel('Sertakan lembar kedua (Transkrip Nilai)').check()
    await expect(teacherPage.getByText('Ada perubahan yang belum disimpan')).toBeVisible()
    const [transcript] = await Promise.all([
      teacherPage.waitForEvent('download'),
      teacherPage.getByRole('button', { name: 'Pratinjau PDF' }).click(),
    ])
    await expectPdf(transcript, 2)
    const secondMinimum = teacherPage.getByLabel('Nilai minimum baris 2')
    await secondMinimum.fill('90')
    await teacherPage.getByRole('button', { name: 'Simpan Template' }).click()
    await expect(teacherPage.getByText('Sudah dipakai baris lain.')).toBeVisible()
    await expect(secondMinimum).toBeFocused()
    await secondMinimum.fill('82,5')
    await teacherPage.getByLabel('Predikat baris 2').fill('Memuaskan')
    await teacherPage.getByRole('button', { name: 'Simpan Template' }).click()
    await expect(teacherPage.getByText('Template sertifikat tersimpan.')).toBeVisible()
    await teacherPage.reload()
    await expect(teacherPage.getByLabel('Nilai minimum baris 2')).toHaveValue('82.5')
    await expect(teacherPage.getByLabel('Predikat baris 2')).toHaveValue('Memuaskan')

    // 5. The student completes the course and finds the certificate.
    const studentContext = await browser.newContext()
    const studentPage = await studentContext.newPage()
    const studentGuard = attachPageErrorGuard(studentPage)
    await loginToDashboard(studentPage, { login: student.username, password })
    await studentPage.goto(`/courses/${course.id}`)
    await expect(studentPage.getByRole('link', { name: 'Sertifikat', exact: true })).toHaveCount(0)
    await studentPage.getByRole('button', { name: `Tandai Bacaan ${slug} selesai` }).click()
    await expect(
      studentPage.getByRole('button', { name: `Batalkan tanda selesai untuk Bacaan ${slug}` }),
    ).toBeVisible()
    const downloadButton = studentPage.getByRole('button', { name: /^Unduh PDF/ })
    await expect(async () => {
      await studentPage.goto('/certificates')
      await expect(downloadButton).toBeVisible({ timeout: 1_500 })
    }).toPass({ timeout: 30_000 })
    const [certificate] = await Promise.all([
      studentPage.waitForEvent('download'),
      downloadButton.click(),
    ])
    await expectPdf(certificate, 2)
    const code = (await studentPage.getByText(/^ELGO-\d{4}-[2-9A-HJ-NP-Z]{8}$/).textContent()) ?? ''
    await studentPage.goto(`/courses/${course.id}?tab=certificates`)
    await expect(studentPage.getByRole('button', { name: /^Unduh PDF/ })).toBeVisible()

    // 6. Anyone can verify it without an account, and learns nothing about the account.
    const publicContext = await browser.newContext()
    const publicPage = await publicContext.newPage()
    const publicGuard = attachPageErrorGuard(publicPage)
    await publicPage.goto('/certificates/verify')
    await publicPage.getByLabel('Kode sertifikat').fill(code.toLowerCase())
    await publicPage.getByRole('button', { name: 'Periksa' }).click()
    await expect(publicPage).toHaveURL(new RegExp(`/certificates/verify/${code}$`))
    await expect(publicPage.getByRole('heading', { name: 'Sertifikat Sah' })).toBeVisible()
    const publicMain = publicPage.locator('main')
    await expect(publicMain).toContainText('Fajar Peserta')
    await expect(publicMain).toContainText(courseTitle)
    await expect(publicMain).not.toContainText(student.username)
    await expect(publicMain).not.toContainText('@')

    // 7. Revoking shows publicly with its reason and stops the student's download.
    await teacherPage.goto(`/courses/${course.id}?tab=certificates`)
    await teacherPage.getByRole('button', { name: 'Cabut sertifikat Fajar Peserta' }).click()
    const revokeDialog = teacherPage.getByRole('dialog')
    await revokeDialog.getByRole('button', { name: 'Cabut Sertifikat' }).click()
    await expect(revokeDialog.getByText('Isi alasan pencabutan.')).toBeVisible()
    await revokeDialog.getByLabel('Alasan pencabutan').fill(revokeReason)
    await revokeDialog.getByRole('button', { name: 'Cabut Sertifikat' }).click()
    await expect(teacherPage.getByText('Sertifikat Fajar Peserta dicabut.')).toBeVisible()

    await publicPage.reload()
    await expect(publicPage.getByRole('heading', { name: 'Sertifikat Dicabut' })).toBeVisible()
    await expect(publicMain).toContainText(revokeReason)
    await studentPage.goto('/certificates')
    await expect(studentPage.getByText(revokeReason)).toBeVisible()
    await expect(downloadButton).toHaveCount(0)

    // 8. Reinstated, the same code is valid again; an unknown code is not.
    await teacherPage.getByRole('button', { name: 'Pulihkan sertifikat Fajar Peserta' }).click()
    await teacherPage
      .getByRole('dialog')
      .getByRole('button', { name: 'Pulihkan Sertifikat' })
      .click()
    await expect(teacherPage.getByText('Sertifikat Fajar Peserta berlaku kembali.')).toBeVisible()
    await publicPage.reload()
    await expect(publicPage.getByRole('heading', { name: 'Sertifikat Sah' })).toBeVisible()
    await publicPage.goto('/certificates/verify/ELGO-2026-22222222')
    await expect(publicPage.getByRole('heading', { name: 'Kode Tidak Ditemukan' })).toBeVisible()

    teacherGuard.assertClean()
    studentGuard.assertClean()
    publicGuard.assertClean()
    await studentContext.close()
    await publicContext.close()
  })
})
