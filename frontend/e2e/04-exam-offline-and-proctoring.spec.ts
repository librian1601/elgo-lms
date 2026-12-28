import { expect, test } from '@playwright/test'
import { E2eApiClient } from './helpers/api.ts'
import { loginToDashboard } from './helpers/auth.ts'
import { E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD, uniqueToken } from './helpers/env.ts'
import { attachPageErrorGuard } from './helpers/pageErrors.ts'

test.describe('Timed Exam Offline Resilience (IndexedDB) & Live Proctoring', () => {
  test('syncs offline answers from IndexedDB, updates live proctoring, auto-grades, and records gradebook', async ({
    browser,
    request,
  }) => {
    const slug = uniqueToken('exam')
    const password = 'ExamUserPass!2026'

    // 1. Seed course, teacher, student, 3 MCQ questions (10 pts each, total 30), and a timed quiz via API.
    const adminApi = await E2eApiClient.login(request, E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD)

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

    const category = await adminApi.createCategory({
      name: `Ujian E2E ${slug}`,
      slug: `cat-${slug}`,
      is_visible: true,
    })
    const course = await adminApi.createCourse({
      category_id: category.id,
      code: `EXM-${slug.slice(-6).toUpperCase()}`,
      short_name: `EXM-${slug.slice(-4).toUpperCase()}`,
      title: `Pemrograman Dasar ${slug}`,
      visibility: 'private',
      show_grades: true,
      self_enrol_enabled: false,
    })
    await adminApi.publishCourse(course.id)
    const section = await adminApi.createSection(course.id, {
      title: 'Evaluasi Tengah Semester',
      summary: 'Bagian ujian berwaktu.',
      is_visible: true,
    })

    await adminApi.enrolUser(course.id, { user_id: teacher.id, role_slug: 'teacher' })
    await adminApi.enrolUser(course.id, { user_id: student.id, role_slug: 'student' })

    const q1 = await adminApi.createQuestion(course.id, {
      kind: 'mcq',
      prompt: 'Berapakah hasil dari 6 + 4?',
      default_points: 10,
      payload: {
        options: [
          { id: 'a', text: '8' },
          { id: 'b', text: '10' },
          { id: 'c', text: '12' },
        ],
        correct_option_id: 'b',
      },
    })
    const q2 = await adminApi.createQuestion(course.id, {
      kind: 'mcq',
      prompt: 'Bahasa pemrograman backend utama elgo-lms adalah?',
      default_points: 10,
      payload: {
        options: [
          { id: 'a', text: 'Go' },
          { id: 'b', text: 'Ruby' },
          { id: 'c', text: 'PHP' },
        ],
        correct_option_id: 'a',
      },
    })
    const q3 = await adminApi.createQuestion(course.id, {
      kind: 'mcq',
      prompt: 'Basis data relasional yang digunakan elgo-lms adalah?',
      default_points: 10,
      payload: {
        options: [
          { id: 'a', text: 'SQLite' },
          { id: 'b', text: 'Oracle' },
          { id: 'c', text: 'PostgreSQL' },
        ],
        correct_option_id: 'c',
      },
    })

    const quizTitle = `UTS Realtime ${slug}`
    const quiz = await adminApi.createQuiz(course.id, section.id, {
      title: quizTitle,
      summary: 'Ujian 3 soal pilihan ganda untuk uji ketahanan offline & pengawasan.',
      is_visible: true,
      time_limit_seconds: 1800,
      max_attempts: 1,
      exam_mode: 'standard',
      shuffle_questions: false,
      shuffle_options: false,
      mix_sections: false,
      show_results_mode: 'immediately',
      max_score: 30,
    })
    await adminApi.setQuizQuestions(quiz.id, {
      questions: [
        { question_id: q1.id, points: 10, page_number: 1, random_include_subcategories: false },
        { question_id: q2.id, points: 10, page_number: 1, random_include_subcategories: false },
        { question_id: q3.id, points: 10, page_number: 1, random_include_subcategories: false },
      ],
    })

    // 2. Launch two isolated browser contexts: teacher (proctor) and student (exam taker).
    const teacherContext = await browser.newContext({
      viewport: { width: 1280, height: 800 },
      locale: 'id-ID',
    })
    const studentContext = await browser.newContext({
      viewport: { width: 1280, height: 800 },
      locale: 'id-ID',
    })

    const teacherPage = await teacherContext.newPage()
    const studentPage = await studentContext.newPage()
    const teacherGuard = attachPageErrorGuard(teacherPage)
    const studentGuard = attachPageErrorGuard(studentPage)

    try {
      // Teacher opens Live Proctoring dashboard and confirms WebSocket is live.
      await loginToDashboard(teacherPage, { login: teacher.username, password })
      await teacherPage.goto(`/courses/${course.id}/quizzes/${quiz.id}/proctor`)
      await expect(teacherPage.getByTestId('proctor-ws-status')).toHaveAttribute(
        'data-ws-state',
        'open',
      )

      // Student opens quiz and starts the timed attempt.
      await loginToDashboard(studentPage, { login: student.username, password })
      await studentPage.goto(`/courses/${course.id}/activities/${quiz.id}`)
      await studentPage.getByRole('button', { name: /Mulai Ujian|Start Exam/i }).click()

      const startConfirmDialog = studentPage.getByRole('dialog')
      await expect(startConfirmDialog).toBeVisible()
      await startConfirmDialog.getByRole('button', { name: /^(Mulai|Start)$/i }).click()

      await expect(studentPage).toHaveURL(
        new RegExp(`/courses/${course.id}/quizzes/${quiz.id}/attempts/[^/]+$`),
      )

      const syncStatus = studentPage.getByTestId('exam-sync-status')
      await expect(syncStatus).toHaveAttribute('data-sync-state', 'success')

      // Teacher sees the student appear in realtime on the Live Proctoring dashboard.
      const studentRow = teacherPage
        .getByTestId('proctor-attempt-row')
        .filter({ hasText: 'Fajar Peserta' })
      await expect(studentRow).toBeVisible()
      await expect(studentRow).toHaveAttribute('data-attempt-status', 'in_progress')
      await expect(studentRow).toHaveAttribute('data-presence', 'online')

      // 3. Online: student answers Question 1 (correct: '10') and waits for sync.
      await expect(studentPage.getByText('Berapakah hasil dari 6 + 4?')).toBeVisible()
      await studentPage.locator('input[type="radio"][value="b"]').check()
      await expect(syncStatus).toHaveAttribute('data-unsynced', '0')
      await expect(syncStatus).toHaveAttribute('data-sync-state', 'success')
      await expect(studentRow).toHaveAttribute('data-answered', '1')

      // 4. Offline resilience: disconnect student browser and answer Q2 & Q3 while offline.
      await studentContext.setOffline(true)
      await expect(syncStatus).toHaveAttribute('data-online', 'false')

      // Navigate to Question 2 and answer 'Go' (option 'a').
      await studentPage.getByRole('button', { name: /Berikutnya|Next/i }).click()
      await expect(
        studentPage.getByText('Bahasa pemrograman backend utama elgo-lms adalah?'),
      ).toBeVisible()
      await studentPage.locator('input[type="radio"][value="a"]').check()

      // Navigate to Question 3 and answer 'PostgreSQL' (option 'c').
      await studentPage.getByRole('button', { name: /Berikutnya|Next/i }).click()
      await expect(
        studentPage.getByText('Basis data relasional yang digunakan elgo-lms adalah?'),
      ).toBeVisible()
      await studentPage.locator('input[type="radio"][value="c"]').check()

      // Verify both offline answers are queued locally in IndexedDB with warning status.
      await expect(syncStatus).toHaveAttribute('data-sync-state', 'warning')
      await expect(syncStatus).toHaveAttribute('data-unsynced', '2')

      // 5. Reconnect and wait for automatic sync of the 2 queued IndexedDB answers.
      await studentContext.setOffline(false)
      await expect(syncStatus).toHaveAttribute('data-online', 'true')
      await expect(syncStatus).toHaveAttribute('data-unsynced', '0')
      await expect(syncStatus).toHaveAttribute('data-sync-state', 'success')

      // 6. Reload the exam page to prove all 3 answers were persisted server-side.
      await studentPage.reload()
      await expect(syncStatus).toHaveAttribute('data-sync-state', 'success')

      // Check Q3 (current URL has ?soal=3), then Q2, then Q1.
      await expect(studentPage.locator('input[type="radio"][value="c"]')).toBeChecked()
      await studentPage.getByRole('button', { name: /Sebelumnya|Previous/i }).click()
      await expect(studentPage.locator('input[type="radio"][value="a"]')).toBeChecked()
      await studentPage.getByRole('button', { name: /Sebelumnya|Previous/i }).click()
      await expect(studentPage.locator('input[type="radio"][value="b"]')).toBeChecked()

      // 7. Verify Live Proctoring dashboard reflects 3/3 progress in realtime.
      await expect(studentRow).toHaveAttribute('data-answered', '3')
      await expect(studentRow).toHaveAttribute('data-total', '3')
      await expect(studentRow).toContainText(/3\s*\/\s*3/)

      // 8. Student submits the exam and receives full auto-graded score (30 / 30).
      await studentPage.locator('header').getByRole('button', { name: /Kumpulkan Ujian|Submit Exam/i }).click()
      const submitDialog = studentPage.getByRole('dialog')
      await expect(submitDialog).toBeVisible()
      await submitDialog.getByRole('button', { name: /Kumpulkan Ujian|Submit Exam/i }).click()

      await expect(studentPage.locator('article[data-attempt-status="graded"]')).toBeVisible()
      await expect(studentPage.locator('[data-score="30"]')).toBeVisible()

      // Proctoring dashboard transitions student row out of in_progress.
      await expect(studentRow).toHaveAttribute('data-attempt-status', /^(graded|submitted)$/)

      // 9. Verify the Gradebook records the student's quiz score (30).
      await teacherPage.goto(`/courses/${course.id}?tab=grades`)
      const gradeRow = teacherPage.locator('tbody tr').filter({ hasText: 'Fajar Peserta' })
      await expect(gradeRow).toBeVisible()
      await expect(gradeRow).toContainText('30')

      teacherGuard.assertClean()
      studentGuard.assertClean()
    } finally {
      await teacherContext.close()
      await studentContext.close()
    }
  })
})
