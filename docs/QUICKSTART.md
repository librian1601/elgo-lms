# Quickstart: the first day with elgo-lms

Two short guides: one for the [administrator](#for-the-administrator) of a school or campus, and one for [teachers](#for-teachers). Names in *italics* are the ones on the screen, with the interface in English. You can change the language in your profile.

`elgo-lms` has to be installed already: see [Install](../README.md#install).

---

## For the administrator

Plan about an hour. You need the setup token that the server shows when it starts:

| Installed with | Where the token is |
| :--- | :--- |
| Windows setup wizard | On the last pages of the wizard, and in `C:\ProgramData\elgo-lms\logs\elgo-lms.log` |
| `.deb`, `.rpm` or `install.sh` on Linux | `sudo journalctl -u elgo-lms -n 50 --no-pager` |
| Docker Compose | `docker compose logs app` |

### 1. Finish the installation

Open `http://localhost:8080/install` on the server, or `https://<your-address>/install` if HTTPS is already set up.

1. **Language and token.** Paste the setup token.
2. **Deployment.** Keep *Standalone* for one server. Enter the PostgreSQL and Redis settings and click *Test connections*.
3. **Institution.** Name, public address and logo. The address has to be the one that users will type, including `https://`: live exams and notifications only work there.
4. **Administrator.** Your user name is `admin`. Choose a long password.
5. **Install.** The portal is ready without a restart.

> **HTTPS is needed as soon as other computers connect.** Browsers do not keep users signed in over plain HTTP. The [deployment guide](DEPLOYMENT.md#3-configure-a-reverse-proxy-caddy-or-nginx) shows how to set it up with Caddy in a few lines.

### 2. Make it your portal

Everything is under *Site administration* in the top bar.

1. **Theme:** *Appearance → Appearance & Theme*. Choose a palette, fonts and corners. The page warns you when a text would be hard to read.
2. **Academic term:** *General → General & Language*, section *Academic Term*. Enter the name and dates, and turn on *Active term* and *Show on homepage*.
3. **Home page:** *Appearance → Homepage Builder*. Drag widgets into sections, change their texts on the right, and look at the *Mobile* view. Visitors see your changes after *Publish*.
4. **Email:** *General → Email (SMTP)*. Without it, nobody can reset a forgotten password by themselves. Send yourself the test email.
5. **Categories:** *Courses → Categories & Courses*. Create one for each department or year. Every course belongs to a category.

### 3. Add people

Create a few accounts by hand under *Users → Users & Roles*, or many at once:

1. Click *Import CSV*, then *Download CSV template*.
2. Fill in one row per person:

   ```csv
   username,firstname,lastname,email,password,role,cohort
   maya.hartono,Maya,Hartono,maya.hartono@example.edu,,teacher,
   sam.rivera,Sam,Rivera,sam.rivera@example.edu,,student,class-10a
   ```

   - `password` may stay empty: a strong one is made for you.
   - `cohort` is optional. It is the ID number of a cohort that exists already (*Users → Cohorts*). Courses that are linked to the cohort enrol its members automatically.
   - One file may have up to 1,000 rows and 2 MB.
3. Upload the file. Nothing is saved yet: the preview marks every row that has a problem.
4. Start the import and **download the report with the passwords right away.** It is shown only once.

**Who may create courses?** The *teacher* role manages courses that it is enrolled in as a teacher. To create courses and arrange them in Edit Mode, a teacher also needs the *Course Creator* role, for the whole site or for one category. Open the user in *Users & Roles* to assign it.

For accounts from Google, Microsoft, LDAP or CAS, and for self-registration, see *Users → Authentication & Registration*.

### 4. Turn on backups

Do this on the first day. A backup that contains everything needs both `--include-db-dump` and `--include-local-storage`.

**Linux** (packages and `install.sh`). Create the folder and a passphrase file, and keep a copy of the passphrase somewhere else:

```bash
sudo install -d -o elgo -g elgo -m 0700 /var/lib/elgo-lms/backups
(umask 077; echo "ELGO_BACKUP_PASSPHRASE=$(openssl rand -hex 24)" | sudo tee /etc/elgo-lms-backup.env >/dev/null)
sudo chmod 0600 /etc/elgo-lms-backup.env
```

Then create `/etc/systemd/system/elgo-lms-backup.service`:

```ini
[Unit]
Description=Backup of elgo-lms

[Service]
Type=oneshot
User=elgo
WorkingDirectory=/var/lib/elgo-lms
Environment=ELGO_CONFIG_PATH=/var/lib/elgo-lms/elgo.yaml
EnvironmentFile=/etc/elgo-lms-backup.env
ExecStart=/bin/sh -c 'exec elgo-lms backup --output "backups/elgo-$$(date +%%F-%%H%%M).zip" --config-mode encrypted --include-db-dump --include-local-storage'
ExecStartPost=/usr/bin/find /var/lib/elgo-lms/backups -name "elgo-*.zip" -mtime +14 -delete
```

and `/etc/systemd/system/elgo-lms-backup.timer`:

```ini
[Unit]
Description=Daily backup of elgo-lms

[Timer]
OnCalendar=*-*-* 02:00
Persistent=true

[Install]
WantedBy=timers.target
```

Start the timer, and make the first backup now:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now elgo-lms-backup.timer
sudo systemctl start elgo-lms-backup && sudo ls -lh /var/lib/elgo-lms/backups
```

**Windows:** create a daily task in the Task Scheduler with the command from the [deployment guide](DEPLOYMENT.md#7-backup--recovery).

Copy the archives to another machine regularly, and try [`elgo-lms restore`](DEPLOYMENT.md#elgo-lms-restore) once before you need it.

### Checklist

- [ ] The portal opens with `https://` from another computer.
- [ ] The test email arrived.
- [ ] A teacher and a student can sign in.
- [ ] The first backup exists, and a copy is on another machine.

---

## For teachers

You need an account with the *Course Creator* role to create a course. If an administrator created the course for you, start with [step 2](#2-fill-the-question-bank): Edit Mode belongs to the person who created the course.

### 1. Create a course and arrange the syllabus

1. Open *My Courses*, create a course, and choose its category and dates.
2. Turn on *Edit mode* in the top bar. It shows the controls for changing the course.
3. *Add section* for each week or topic, and *Add an activity or resource* inside it: a page, a file, an assignment, a forum, a SCORM or H5P package, and others.
4. **Arrange everything by dragging** the handle on the left, also from one section to another. The `⋮` menu has *Move up*, *Move down* and *Move to section…*, and the keyboard works too: `Space`, arrow keys, `Space`.
5. Add students in the *Participants* tab, and publish the course when it is ready.

### 2. Fill the question bank

Open the *Question Bank* tab of the course and click *Import Questions*. The simplest format is **Aiken**, a plain text file:

```text
What does a cut axis do to a bar chart?
A. It makes the data wrong
B. It makes small differences look large
C. It removes the outliers
ANSWER: B

Which value is most affected by an outlier?
A. Mean
B. Median
C. Mode
ANSWER: A
```

- Options start with `A.`, `B.` and so on, and an empty line separates the questions. For weighted answers, write `ANSWER: A=5, B=4, C=3`.
- You always see a preview before anything is saved.
- GIFT, Blackboard and ExamView, ELGO and Moodle XML, and Missing Word work as well. **CSV is not a format for questions**: if yours are in a spreadsheet, arrange them as Aiken text.

### 3. Give an exam and watch it

1. Add a *Quiz* to the course. In its *Settings* tab, set the time limit, the opening and closing time and the number of attempts. For an exam, choose *Strict exam (fullscreen)* as the exam type.
2. In the *Questions* tab, take questions from the bank, or let the program draw random ones from a category.
3. Open the preview to see the exam as a student does.
4. During the exam, open the quiz and click *Live Proctoring*. You see who is connected, how far everybody is, and how often somebody left the window. You can give one student more time or submit an exam.

Tell your students: **if the connection breaks, keep going.** The answers stay on the device and are sent when it is back. The page should stay open until it says that everything is saved.

Afterwards, *Results* has the scores, and *Reports & Analysis* shows which questions were too hard or unclear, with export to CSV, XLSX and PDF. The scores are also in the *Grades* tab of the course.

### 4. Turn on certificates

A certificate is issued when a student completes the course, so the course first needs to know what "complete" means.

1. For each activity that counts, open its settings and choose under *Completion & Prerequisites* how it is completed, for example by viewing it, submitting it or reaching a grade.
2. Open the *Certificates* tab of the course and *Certificate Template*. A finished layout is there already. Drag the name, date and QR code where you want them, or upload a background.
3. If you like, turn on *Include a second page (Grade Transcript)*.
4. Check the result with *Preview PDF*.
5. Turn on *Enable certificates* and *Issue automatically when the course is completed*, then *Save Template*.

Students find their certificates in the profile menu. Anyone can scan the QR code to check that a certificate is genuine; the page never shows grades.

For students who had finished before you turned this on, use *Issue Manually* in *Issued Certificates*.
