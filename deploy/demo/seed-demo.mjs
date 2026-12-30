#!/usr/bin/env node
/**
 * Fills a new, empty installation of elgo-lms with sample data.
 *
 * reset-demo.sh starts it against a server in Setup Mode. Everything goes through
 * the REST API that the web interface uses: the web installer first, then the
 * administrator, the teacher and the students. The installer refuses a database
 * that is already in use, so this script cannot change an existing portal.
 *
 * Names, courses and questions are made up. Addresses use example.edu, which
 * nobody can receive mail at. Dates are relative to the moment of the reset.
 *
 * Needs Node.js 22 and no packages. Environment:
 *   DEMO_BASE_URL       server to fill, such as http://127.0.0.1:18080
 *   DEMO_SETUP_TOKEN    ELGO_SETUP_TOKEN of that server
 *   DEMO_APP_URL        public address of the demo
 *   DEMO_STORAGE_DIR    upload directory of the demo
 *   DEMO_SHOW_ACCOUNTS  no: leave the demo accounts out of the home page
 *   DEMO_CLASS_PASSWORD password of the other sample students (default: random,
 *                       so that nobody can sign in as them)
 */
import { randomBytes } from 'node:crypto'

const BASE_URL = required('DEMO_BASE_URL')
const SHOW_ACCOUNTS = process.env.DEMO_SHOW_ACCOUNTS !== 'no'
const CLASS_PASSWORD = process.env.DEMO_CLASS_PASSWORD || `${randomBytes(18).toString('hex')}-A1`

/** The public accounts of the demo. deploy/demo/README.md lists them too. */
const ACCOUNTS = {
  admin: { login: 'admin', password: 'DemoAdmin#2026' },
  teacher: { login: 'teacher', password: 'DemoTeacher#2026' },
  student: { login: 'student', password: 'DemoStudent#2026' },
}

/** Classmates of the demo student. `level` is how much they know, from 0 to 1. */
const CLASSMATES = [
  { username: 'ana.lopez', first_name: 'Ana', last_name: 'Lopez', level: 0.95 },
  { username: 'ben.carter', first_name: 'Ben', last_name: 'Carter', level: 0.7 },
  { username: 'chen.wei', first_name: 'Chen', last_name: 'Wei', level: 0.88 },
  { username: 'dewi.lestari', first_name: 'Dewi', last_name: 'Lestari', level: 0.92 },
  { username: 'emeka.obi', first_name: 'Emeka', last_name: 'Obi', level: 0.6 },
  { username: 'fatima.noor', first_name: 'Fatima', last_name: 'Noor', level: 0.8 },
  { username: 'george.hill', first_name: 'George', last_name: 'Hill', level: 0.45 },
  { username: 'hana.suzuki', first_name: 'Hana', last_name: 'Suzuki', level: 0.85 },
]

function required(name) {
  const value = process.env[name]
  if (!value) {
    throw new Error(`${name} is required`)
  }
  return value
}

/** The time `days` from now, at a full hour in UTC. */
function at(days, hour = 9) {
  const date = new Date()
  date.setUTCDate(date.getUTCDate() + days)
  date.setUTCHours(hour, 0, 0, 0)
  return date.toISOString()
}

const day = (days) => at(days).slice(0, 10)

async function call(method, path, { token, setupToken, json, form } = {}) {
  const headers = {}
  if (token) {
    headers.Authorization = `Bearer ${token}`
  }
  if (setupToken) {
    headers['X-Setup-Token'] = setupToken
  }
  if (json !== undefined) {
    headers['Content-Type'] = 'application/json'
  }
  const response = await fetch(new URL(path, BASE_URL), {
    method,
    headers,
    body: json === undefined ? form : JSON.stringify(json),
    signal: AbortSignal.timeout(60_000),
  })
  const text = await response.text()
  if (!response.ok) {
    throw new Error(`${method} ${path} answered ${response.status}: ${text.slice(0, 500)}`)
  }
  return text === '' ? undefined : JSON.parse(text)
}

/** The API as one signed-in user. */
async function signIn({ login, password }) {
  const session = await call('POST', '/api/v1/auth/login', { json: { login, password } })
  const token = session.access_token
  return {
    get: (path) => call('GET', path, { token }),
    post: (path, json) => call('POST', path, { token, json }),
    put: (path, json) => call('PUT', path, { token, json }),
    patch: (path, json) => call('PATCH', path, { token, json }),
    putForm: (path, form) => call('PUT', path, { token, form }),
  }
}

async function install() {
  const form = new FormData()
  const payload = {
    locale: 'en',
    deployment_profile: 'standalone',
    database: { use_env: true },
    redis: { use_env: true },
    storage: { driver: 'local', local_dir: required('DEMO_STORAGE_DIR') },
    institution: {
      name: 'Example Academy',
      preset_id: 'oxford-navy',
      app_url: required('DEMO_APP_URL'),
    },
    admin: {
      full_name: 'Demo Administrator',
      email: 'admin@example.edu',
      password: ACCOUNTS.admin.password,
    },
  }
  form.append('payload', new Blob([JSON.stringify(payload)], { type: 'application/json' }))
  await call('POST', '/api/v1/install/complete', { setupToken: required('DEMO_SETUP_TOKEN'), form })
}

async function createPeople(admin) {
  const create = (user) =>
    admin.post('/api/v1/users', {
      email: `${user.username}@example.edu`,
      force_password_change: false,
      preferred_language: 'en',
      ...user,
    })
  const teacher = await create({
    username: ACCOUNTS.teacher.login,
    first_name: 'Maya',
    last_name: 'Hartono',
    password: ACCOUNTS.teacher.password,
    role_slug: 'teacher',
  })
  // Courses can be arranged in Edit Mode by whoever created them.
  await admin.post(`/api/v1/users/${teacher.id}/roles`, { role_slug: 'course_creator', context_type: 'system' })
  const student = await create({
    username: ACCOUNTS.student.login,
    first_name: 'Sam',
    last_name: 'Rivera',
    password: ACCOUNTS.student.password,
    role_slug: 'student',
  })
  const classmates = []
  for (const { level, ...person } of CLASSMATES) {
    classmates.push({
      ...(await create({ ...person, password: CLASS_PASSWORD, role_slug: 'student' })),
      level,
      login: person.username,
      password: CLASS_PASSWORD,
    })
  }
  return { teacher, students: [{ ...student, level: 0.9, ...ACCOUNTS.student }, ...classmates] }
}

/** The teacher who creates a course is enrolled in it by the server. */
async function createCourse(admin, teacher, people, course) {
  const created = await teacher.post('/api/v1/courses', {
    visibility: 'public',
    visible: true,
    completion_enabled: true,
    show_completion_conditions: true,
    show_grades: true,
    show_activity_dates: true,
    self_enrol_enabled: false,
    ...course,
  })
  await admin.post(`/api/v1/courses/${created.id}/publish`)
  for (const student of people.students) {
    await admin.post(`/api/v1/courses/${created.id}/enrollments`, { user_id: student.id, role_slug: 'student' })
  }
  return created
}

/** Helpers that add content to a course, as its teacher. */
function author(teacher, course) {
  const section = (title, summary = '') =>
    teacher.post(`/api/v1/courses/${course.id}/sections`, { title, summary, is_visible: true })
  const add = (kind) => (to, body) =>
    teacher.post(`/api/v1/courses/${course.id}/sections/${to.id}/${kind}`, { is_visible: true, ...body })
  return {
    section,
    page: (to, title, body, summary = '') =>
      add('activities')(to, { kind: 'page', title, summary, content_format: 'markdown', body }),
    assignment: add('assignments'),
    forum: add('forums'),
    quiz: add('quizzes'),
    rule: (activity, rule) => teacher.put(`/api/v1/activities/${activity.id}/completion-rule`, rule),
    async questions(name, list) {
      const category = await teacher.post(`/api/v1/courses/${course.id}/question-categories`, { name })
      const created = []
      for (const question of list) {
        created.push({
          ...question,
          ...(await teacher.post(`/api/v1/courses/${course.id}/questions`, {
            category_id: category.id,
            kind: question.kind,
            prompt: question.prompt,
            payload: question.payload,
            default_points: 10,
          })),
        })
      }
      return created
    },
    place: (quiz, questions) =>
      teacher.put(`/api/v1/quizzes/${quiz.id}/questions`, {
        questions: questions.map((question, index) => ({
          slot_type: 'fixed',
          question_id: question.id,
          points: 10,
          page_number: Math.floor(index / 2) + 1,
        })),
      }),
  }
}

function choice(prompt, options, correct, explanation) {
  return {
    kind: 'mcq',
    prompt,
    payload: {
      options: options.map((text, index) => ({ id: 'abcd'[index], text })),
      correct_option_id: 'abcd'[correct],
      explanation,
    },
    right: { option_id: 'abcd'[correct] },
    wrong: { option_id: 'abcd'[(correct + 1) % options.length] },
  }
}

function statement(prompt, correct, explanation) {
  return {
    kind: 'true_false',
    prompt,
    payload: { correct_answer: correct, explanation },
    right: { value: correct },
    wrong: { value: !correct },
  }
}

function word(prompt, accepted, wrong) {
  return {
    kind: 'short_answer',
    prompt,
    payload: { accepted_answers: accepted, case_sensitive: false },
    right: { text: accepted[0] },
    wrong: { text: wrong },
  }
}

/**
 * Takes a quiz as a student. The same student always knows the same answers.
 * With `upTo`, only that many questions are answered and the exam stays open.
 */
async function takeQuiz(student, quiz, questions, seed, upTo) {
  const attempt = await student.api.post(`/api/v1/quizzes/${quiz.id}/attempts`)
  const responses = questions.slice(0, upTo).map((question, index) => {
    const luck = ((seed * 37 + index * 53) % 100) / 100
    return { question_id: question.id, seq: 1, answer_payload: luck < student.level ? question.right : question.wrong }
  })
  if (responses.length > 0) {
    await student.api.put(`/api/v1/quiz-attempts/${attempt.id}/responses`, { responses })
  }
  if (upTo === undefined) {
    await student.api.post(`/api/v1/quiz-attempts/${attempt.id}/submit`)
  }
}

async function dataLiteracy(admin, teacher, people, category) {
  const course = await createCourse(admin, teacher, people, {
    category_id: category.id,
    code: 'DL101',
    title: 'Introduction to Data Literacy',
    short_name: 'Data Literacy',
    summary:
      'Read charts with a critical eye, describe data with simple statistics, and present findings that others can trust.',
    start_date: at(-28),
    end_date: at(70),
    tags: ['data', 'statistics', 'research skills'],
  })
  const add = author(teacher, course)

  const welcome = await add.section('Welcome', 'What this course is about, and where to ask questions.')
  const guide = await add.page(
    welcome,
    'Course guide',
    [
      '## Welcome to the course',
      '',
      'Every day we meet numbers that try to convince us of something. In this course you learn to **ask good questions of data** before you believe it.',
      '',
      '### How it works',
      '',
      '1. Read the material of the week.',
      '2. Discuss it in the forum.',
      '3. Check yourself with the quiz, as often as you like.',
      '',
      '### Grading',
      '',
      '| Part | What counts |',
      '| :--- | :--- |',
      '| Assignment | Clear question, honest chart, sound conclusion |',
      '| Quiz | Best of your attempts |',
      '| Midterm exam | One attempt, 90 minutes |',
    ].join('\n'),
    'Goals, schedule and grading.',
  )
  const { activity: forum } = await add.forum(welcome, {
    title: 'Questions and answers',
    summary: 'Ask anything about the course. Answers help everybody.',
    forum_type: 'general',
    allow_student_threads: true,
  })

  const reading = await add.section('Week 1: Reading charts', 'How scales, samples and colors shape what we see.')
  const charts = await add.page(
    reading,
    'What a chart can hide',
    [
      '## Three questions for every chart',
      '',
      '- **Where does the axis start?** A bar chart that does not start at zero makes small differences look large.',
      '- **Who was asked?** Twenty volunteers are not a whole city.',
      '- **What is missing?** A single year says nothing about a trend.',
      '',
      '> Correlation is a reason to look closer, not an explanation.',
      '',
      '### Try it',
      '',
      'Find a chart in the news and answer the three questions. Bring it to the forum.',
    ].join('\n'),
    'Axes, samples and missing context.',
  )
  const report = await add.assignment(reading, {
    title: 'Critique a chart from the news',
    summary: 'One page about a chart of your choice.',
    instructions:
      '<p>Choose a chart from a newspaper or website and write about one page:</p><ul><li>What does it claim?</li><li>Which of the three questions does it leave open?</li><li>How would you draw it?</li></ul>',
    submission_type: 'text',
    max_score: 100,
    due_at: at(5, 16),
    allow_late: true,
  })

  const describing = await add.section('Week 2: Describing data', 'Mean, median and spread, and when to use which.')
  await add.page(
    describing,
    'Mean, median and outliers',
    [
      '## One number for many',
      '',
      'The **mean** shares everything out equally. The **median** is the one in the middle. When a few values are very large, the two tell different stories.',
      '',
      '| Household | Monthly income |',
      '| :--- | ---: |',
      '| A | 2,100 |',
      '| B | 2,300 |',
      '| C | 2,400 |',
      '| D | 14,000 |',
      '',
      'The mean is 5,200, and nobody here earns anything like it. The median is 2,350.',
    ].join('\n'),
    'Why averages mislead.',
  )
  const questions = await add.questions('Charts and averages', [
    choice(
      'A bar chart starts at 90 instead of 0. What happens?',
      ['Small differences look large', 'Large differences look small', 'Nothing changes', 'The data becomes wrong'],
      0,
      'Cutting the axis exaggerates differences.',
    ),
    choice(
      'Which value is least affected by a single extreme number?',
      ['The mean', 'The median', 'The sum', 'The range'],
      1,
      'The median depends only on the middle of the sorted values.',
    ),
    statement('Two values that rise together prove that one causes the other.', false, 'Something else may cause both.'),
    word('What do we call a value that lies far away from all the others?', ['outlier', 'an outlier'], 'average'),
    choice(
      'You want to know what all 2,000 students of a school think. Which sample is best?',
      ['Your own class', 'Students who volunteer', '100 students drawn by lot', 'The student council'],
      2,
      'Only a random draw gives everybody the same chance.',
    ),
    statement('The mean of 2, 4 and 9 is 5.', true, '15 divided by 3 is 5.'),
  ])
  const quiz = await add.quiz(describing, {
    title: 'Check yourself: charts and averages',
    summary: 'Six short questions. Your best attempt counts.',
    instructions: '<p>Take it as often as you like. You see the answers right after each attempt.</p>',
    time_limit_seconds: 20 * 60,
    max_attempts: 0,
    grading_method: 'highest',
    exam_mode: 'standard',
    shuffle_questions: false,
    shuffle_options: false,
    show_results_mode: 'immediately',
    max_score: 100,
  })
  await add.place(quiz, questions)

  const examination = await add.section('Midterm', 'One attempt, supervised live by the teacher.')
  const examQuestions = await add.questions('Midterm exam', [
    choice(
      'A survey reports "9 out of 10 users recommend us". What should you ask first?',
      ['Which font was used?', 'Who was asked, and how many?', 'Is ten a round number?', 'Was it published on a Monday?'],
      1,
      'Without the sample, the number means nothing.',
    ),
    choice(
      'Which chart shows best how a value develops over twelve months?',
      ['A pie chart', 'A line chart', 'A single number', 'A word cloud'],
      1,
      'Lines show change over time.',
    ),
    statement('A larger sample always removes bias.', false, 'A biased way of asking stays biased, however many answer.'),
    word('What is the middle value of a sorted list called?', ['median', 'the median'], 'mean'),
    choice(
      'Prices rise from 50 to 60. By how much is that?',
      ['10 percent', '12 percent', '20 percent', '60 percent'],
      2,
      '10 is 20 percent of 50.',
    ),
    statement('A percentage should be reported together with the size of the group.', true, 'Half of two people is one.'),
    choice(
      'Which statement does a strong correlation support?',
      ['One causes the other', 'Both change together', 'Both are equal', 'Neither can be measured'],
      1,
      'It describes a relationship, not its cause.',
    ),
    word('Which chart divides a circle into slices?', ['pie chart', 'pie', 'a pie chart'], 'line chart'),
  ])
  const exam = await add.quiz(examination, {
    title: 'Midterm exam',
    summary: 'Eight questions, 90 minutes, one attempt.',
    instructions: '<p>Answers are saved while you work, also when the connection breaks. Good luck!</p>',
    time_limit_seconds: 90 * 60,
    open_at: at(-1),
    close_at: at(2, 20),
    max_attempts: 1,
    grading_method: 'highest',
    exam_mode: 'strict',
    shuffle_questions: false,
    shuffle_options: false,
    show_results_mode: 'after_close',
    max_score: 100,
  })
  await add.place(exam, examQuestions)

  await add.rule(guide, { mode: 'auto', require_view: true })
  await add.rule(charts, { mode: 'auto', require_view: true })
  await add.rule(report, { mode: 'auto', require_submit: true })
  await add.rule(quiz, { mode: 'auto', require_submit: true })

  // The class at work. The demo student leaves the assignment and the exam open.
  const feedback = [
    'Excellent: you noticed the cut axis and drew a better chart.',
    'Good questions. Say more about who was asked.',
    'Clear and well argued.',
    'A good start. Which claim does the chart make, exactly?',
  ]
  for (const [index, student] of people.students.entries()) {
    student.api = await signIn(student)
    await student.api.post(`/api/v1/activities/${guide.id}/view`)
    await student.api.post(`/api/v1/activities/${charts.id}/view`)
    if (index > 0) {
      const form = new FormData()
      form.append(
        'text_content',
        'The chart claims that sales have exploded. Its axis starts at 95, so a rise of three percent fills the whole page. ' +
          'It does not say how many shops were counted. I would start the axis at zero and show the last five years.',
      )
      await student.api.putForm(`/api/v1/assignments/${report.id}/submissions/me`, form)
    }
    await takeQuiz(student, quiz, questions, index + 1)
  }
  const submissions = await teacher.get(`/api/v1/assignments/${report.id}/submissions`)
  // The last two are still waiting for the teacher.
  for (const [index, submission] of submissions.items.slice(0, -2).entries()) {
    const student = people.students.find((person) => person.id === submission.user.id)
    await teacher.put(`/api/v1/assignments/${report.id}/submissions/${submission.id}/grade`, {
      score: Math.round(55 + 42 * (student?.level ?? 0.7)),
      feedback: feedback[index % feedback.length],
    })
  }
  for (const [index, student] of people.students.slice(1, 7).entries()) {
    await takeQuiz(student, exam, examQuestions, index + 3, index < 2 ? undefined : 2 + index)
  }

  const [demoStudent, first] = people.students
  const thread = await first.api.post(`/api/v1/forums/${forum.id}/threads`, {
    title: 'Is a cut axis always wrong?',
    body_html:
      '<p>Weather charts never start at zero, and nobody complains. When is it fine to cut the axis?</p>',
  })
  await teacher.post(`/api/v1/forum-threads/${thread.id}/posts`, {
    body_html:
      '<p>Good question. Lines show <strong>change</strong>, so their axis may start anywhere. Bars show <strong>size</strong>, so theirs should start at zero.</p>',
  })
  await demoStudent.api.post(`/api/v1/forum-threads/${thread.id}/posts`, {
    body_html: '<p>So it depends on what the eye compares: a slope or a length. Thank you!</p>',
  })
  return { course, exam, quiz, report }
}

async function digitalSafety(admin, teacher, people, category) {
  const course = await createCourse(admin, teacher, people, {
    category_id: category.id,
    code: 'DS100',
    title: 'Digital Safety Essentials',
    short_name: 'Digital Safety',
    summary: 'Strong passwords, careful clicks and private data that stays private: a short course with a certificate.',
    start_date: at(-60),
    end_date: at(120),
    tags: ['safety', 'privacy'],
  })
  const add = author(teacher, course)
  const basics = await add.section('The essentials', 'Three short readings.')
  const readings = []
  for (const [title, body] of [
    ['Passwords that hold', 'Use a **long** password, a different one for each service, and let a password manager remember them.'],
    ['Recognizing phishing', 'Somebody is in a hurry, asks for a password, and the address looks *almost* right? Stop, and ask by another way.'],
    ['Your data, your decision', 'Before you share something, ask who can see it, for how long, and whether you could take it back.'],
  ]) {
    const page = await add.page(basics, title, body)
    await add.rule(page, { mode: 'manual' })
    readings.push(page)
  }

  const template = await teacher.get(`/api/v1/courses/${course.id}/certificate/template`)
  const configure = (automatic) =>
    teacher.put(`/api/v1/courses/${course.id}/certificate/template`, {
      title: 'Certificate of Completion',
      is_enabled: true,
      auto_issue_on_completion: automatic,
      orientation: template.orientation,
      code_prefix: 'DEMO',
      elements: template.elements,
      transcript_config: template.transcript_config,
    })
  // Issued by hand here, so that the reset does not have to wait for the server.
  await configure(false)
  const graduates = people.students.slice(0, 5)
  for (const student of graduates) {
    for (const page of readings) {
      await student.api.put(`/api/v1/activities/${page.id}/completion`, { status: 'completed' })
    }
  }
  await teacher.post(`/api/v1/courses/${course.id}/certificates/issue`, { user_ids: graduates.map((student) => student.id) })
  await configure(true)
  return course
}

async function portal(admin) {
  await admin.patch('/api/v1/admin/site', {
    academic_term: {
      name: 'Current Term',
      start_date: day(-28),
      end_date: day(91),
      is_active: true,
      is_visible: true,
    },
  })
  for (const [title, body_html, pinned] of [
    ['Welcome to Example Academy', '<p>This portal shows what elgo-lms can do. Everything here is sample data.</p>', true],
    ['Library open until 20:00', '<p>During the exam weeks the library stays open two hours longer.</p>', false],
    ['Registration for next term', '<p>Course registration for the next term opens at the end of the month.</p>', false],
  ]) {
    await admin.post('/api/v1/portal/announcements', { title, body_html, pinned, published: true })
  }
  for (const [title, starts, ends, location] of [
    ['Open lab: working with spreadsheets', at(2, 13), at(2, 15), 'Computer room 2'],
    ['Midterm week', at(6, 8), at(10, 16), 'All rooms'],
    ['Parents and guardians evening', at(14, 17), at(14, 19), 'Main hall'],
  ]) {
    await admin.post('/api/v1/portal/agenda', { title, starts_at: starts, ends_at: ends, location, published: true })
  }

  const widget = (id, type, props) => ({ id, type, hidden: false, props })
  const section = (id, layout, surface, ...columns) => ({
    id,
    layout,
    surface,
    hidden: false,
    columns: columns.map((widgets) => ({ widgets })),
  })
  const sections = [
    section('hero', '1-col', 'default', [
      widget('hero-banner', 'hero_banner', {
        eyebrow: 'Example Academy',
        title: 'Learn together, wherever you are',
        subtitle: 'Courses, assignments, live exams and certificates in one place.',
        primary_cta_label: 'Browse courses',
        primary_cta_href: '/courses',
        secondary_cta_label: 'Sign in',
        secondary_cta_href: '/login',
        alignment: 'split',
        show_search: true,
        media_url: '',
      }),
    ]),
    section('courses', '1-col', 'subtle', [
      widget('featured-courses', 'featured_courses', {
        title: 'Courses this term',
        subtitle: 'Open to everybody who wants to look around.',
        limit: 6,
        show_category_filter: false,
        empty_text: 'New courses are coming soon.',
      }),
    ]),
    section('news', '2-col-66-33', 'default',
      [widget('announcements', 'portal_announcements', { title: 'News', limit: 3, show_excerpt: true })],
      [
        widget('agenda', 'academic_agenda_term', {
          title: 'Agenda',
          show_term_banner: true,
          show_upcoming_agenda: true,
          agenda_limit: 3,
        }),
      ],
    ),
    section('why', '1-col', 'subtle', [
      widget('features', 'feature_cards', {
        title: 'Made for teaching',
        subtitle: '',
        columns: 3,
        items: [
          { icon: 'timer', title: 'Exams that survive a lost connection', description: 'Answers are kept on the device and sent when it is back online.', href: '' },
          { icon: 'chart', title: 'Results at a glance', description: 'A gradebook, item analysis and reports to download.', href: '' },
          { icon: 'award', title: 'Certificates to verify', description: 'Every certificate has a QR code that anybody can check.', href: '/certificates/verify' },
        ],
      }),
    ]),
  ]
  if (SHOW_ACCOUNTS) {
    const row = (who, { login, password }) => `<li><strong>${who}:</strong> ${login} / ${password}</li>`
    sections.splice(1, 0,
      section('accounts', '1-col', 'accent', [
        widget('demo-accounts', 'rich_text_media', {
          title: 'Try it yourself',
          body_html:
            `<ul>${row('Administrator', ACCOUNTS.admin)}${row('Teacher', ACCOUNTS.teacher)}${row('Student', ACCOUNTS.student)}</ul>` +
            '<p>This is a public demo: everybody sees what you enter, and all of it is deleted regularly. Do not enter personal data.</p>',
          media_url: '',
          media_alt: '',
          media_position: 'none',
        }),
      ]),
    )
  }
  const { version } = await admin.get('/api/v1/admin/portal/homepage')
  await admin.post('/api/v1/admin/portal/homepage/publish', {
    layout: { schema_version: 1, sections },
    ...(version ? { version } : {}),
  })
}

async function main() {
  console.log('Installing the demo portal...')
  await install()
  const admin = await signIn(ACCOUNTS.admin)

  console.log('Creating accounts, courses and results...')
  const people = await createPeople(admin)
  const teacher = await signIn(ACCOUNTS.teacher)
  const science = await admin.post('/api/v1/categories', { name: 'Science and Research', slug: 'science-research', is_visible: true, sort_order: 1 })
  const skills = await admin.post('/api/v1/categories', { name: 'Everyday Skills', slug: 'everyday-skills', is_visible: true, sort_order: 2 })
  const literacy = await dataLiteracy(admin, teacher, people, science)
  const safety = await digitalSafety(admin, teacher, people, skills)
  await portal(admin)

  // For scripts/capture-screenshots.mjs.
  console.log(
    JSON.stringify({
      course: literacy.course.id,
      exam: literacy.exam.id,
      quiz: literacy.quiz.id,
      assignment: literacy.report.id,
      certificateCourse: safety.id,
    }),
  )
}

await main()
