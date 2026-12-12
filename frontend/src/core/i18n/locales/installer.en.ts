import type { installerIdMessages } from './installer.id.ts'

// Web installer (/install), shown while the backend runs in Setup Mode.
export const installerEnMessages: Readonly<Record<keyof typeof installerIdMessages, string>> = {
  'install.documentTitle': 'elgo-lms setup',
  'install.brandTagline': 'Setup assistant',
  'install.checkingServer': 'Checking the server…',
  'install.unreachableTitle': 'Cannot reach the server',
  'install.unreachableBody':
    'Make sure the elgo-lms backend is running and reachable from this browser, then try again.',
  'install.stepsAria': 'Installation steps',
  'install.stepCounter': 'Step {current} of {total}',
  'install.stepCompleted': 'completed',
  'install.stepCurrent': 'current step',
  'install.back': 'Back',
  'install.next': 'Continue',

  'install.step.welcome': 'Language & token',
  'install.step.connections': 'Database & services',
  'install.step.institution': 'Institution & theme',
  'install.step.admin': 'Administrator',
  'install.step.review': 'Review & install',

  // Step 1: language and setup token
  'install.welcome.title': 'Welcome to elgo-lms',
  'install.welcome.subtitle':
    "This assistant sets up the database, your institution's identity and the first administrator account. Nothing is saved before the last step.",
  'install.welcome.languageLegend': 'Installation language',
  'install.welcome.languageHint':
    'Becomes the language of the whole portal; you can change it anytime in Site Administration.',
  'install.welcome.tokenLabel': 'Setup token',
  'install.welcome.tokenHint':
    "Copy it from the server's terminal log: the “Setup token” line of the “elgo-lms is not installed yet” banner. If the server runs with ELGO_SETUP_TOKEN, enter that value.",
  'install.welcome.tokenRequired': 'Enter the setup token.',
  'install.welcome.verify': 'Verify & continue',
  'install.welcome.verifying': 'Verifying…',
  'install.welcome.restartNote': 'The server generates a new token every time it restarts.',

  // Step 2: database, Redis and storage
  'install.connections.title': 'Database, Redis & storage',
  'install.connections.subtitle':
    'Connect elgo-lms to the services you prepared. Passwords stay in the memory of this page only.',
  'install.db.title': 'PostgreSQL',
  'install.db.description': 'Version 16 or later, with a database that is still empty.',
  'install.db.useEnv': 'Use the server environment configuration (DATABASE_URL)',
  'install.db.useEnvHint':
    'The server already has DATABASE_URL. Its value is never shown and never copied into elgo.yaml.',
  'install.db.host': 'Host',
  'install.db.port': 'Port',
  'install.db.database': 'Database name',
  'install.db.user': 'User',
  'install.db.password': 'Password',
  'install.db.passwordHint': 'Leave empty if the server does not require one.',
  'install.db.sslMode': 'SSL mode',
  'install.db.sslHint':
    '“prefer” suits a local server; use “verify-full” for a managed database service.',
  'install.redis.title': 'Redis',
  'install.redis.description': 'Permission cache, sign-in rate limits and realtime exam broadcasts.',
  'install.redis.useEnv': 'Use the server environment configuration (REDIS_URL / REDIS_ADDR)',
  'install.redis.useEnvHint':
    'The server already has a Redis address. Its value is never shown and never copied into elgo.yaml.',
  'install.redis.addr': 'Address (host:port)',
  'install.redis.db': 'DB number',
  'install.redis.password': 'Password',
  'install.redis.passwordHint': 'Leave empty if Redis has no password.',
  'install.storage.title': 'File storage',
  'install.storage.description': 'Where logos, course materials and assignment files are kept.',
  'install.storage.driver': 'Storage type',
  'install.storage.local': 'Local disk',
  'install.storage.localHint': 'A folder on this server.',
  'install.storage.s3': 'S3 / S3-compatible',
  'install.storage.s3Hint': 'AWS S3, Cloudflare R2, MinIO or DigitalOcean Spaces.',
  'install.storage.localDir': 'Storage folder',
  'install.storage.localDirHint':
    "Relative to the server's working directory; created when it does not exist.",
  'install.storage.s3Endpoint': 'S3 endpoint (optional)',
  'install.storage.s3EndpointPlaceholder':
    'e.g. https://s3.campus.edu or https://<account>.r2.cloudflarestorage.com',
  'install.storage.s3EndpointHint':
    'Leave empty for standard AWS S3; required for MinIO, Cloudflare R2 or DigitalOcean Spaces.',
  'install.storage.s3Region': 'Region',
  'install.storage.s3RegionHint':
    'Examples: us-east-1 (AWS/MinIO), ap-southeast-1 (AWS Singapore) or auto (Cloudflare R2).',
  'install.storage.s3Bucket': 'Bucket name',
  'install.storage.s3BucketPlaceholder': 'e.g. elgo-uploads',
  'install.storage.s3AccessKeyId': 'Access key ID',
  'install.storage.s3SecretAccessKey': 'Secret access key',
  'install.storage.s3CredentialsHint':
    'Credentials stay in the memory of this page only and are never shown in the summary.',
  'install.storage.s3Prefix': 'Folder prefix (optional)',
  'install.storage.s3PrefixHint':
    'Subfolder inside the bucket, such as campus/uploads. No leading dot or “..”.',
  'install.storage.s3ForcePathStyle': 'Use path-style URLs (Force Path Style)',
  'install.storage.s3ForcePathStyleHint':
    'Enable for MinIO and some local S3-compatible services.',
  'install.connections.test': 'Test connections',
  'install.connections.testing': 'Testing connections…',
  'install.connections.resultsTitle': 'Connection test results',
  'install.connections.needTest': 'Test the connections with the current values before continuing.',
  'install.connections.allOk': 'All connections succeeded. You can continue.',
  'install.connections.someFailed': 'Fix the failing components, then test again.',
  'install.connections.serverVersion': 'Server version: {version}',
  'install.connections.alreadyInstalledTitle': 'This database is already installed',
  'install.connections.alreadyInstalledBody':
    "This database already has an elgo-lms System Administrator. The installer never overwrites it: choose an empty database, or start the server with that installation's elgo.yaml.",
  'install.status.ok': 'OK',
  'install.status.warning': 'Warning',
  'install.status.error': 'Failed',
  'install.check.ok.database': 'Connected to PostgreSQL.',
  'install.check.ok.redis': 'Connected to Redis.',
  'install.check.ok.storage': 'The server can write to this folder.',
  'install.check.ok.storageS3': 'Connected to the S3 bucket and writable.',
  'install.check.unreachable': 'Not reachable at this address.',
  'install.check.timeout': 'Did not answer within 5 seconds.',
  'install.check.authFailed': 'The credentials were rejected by the server.',
  'install.check.databaseMissing': 'The database does not exist; create it first.',
  'install.check.bucketMissing': 'The S3 bucket does not exist; create it first.',
  'install.check.unsupportedVersion': 'PostgreSQL is too old; version 16 or later is required.',
  'install.check.alreadyInstalled': 'Already holds an elgo-lms installation.',
  'install.check.notWritable': 'The server cannot create or write to this folder.',
  'install.check.envMissing': 'The server environment variable is not set.',
  'install.check.invalidSettings': 'Some settings are not valid.',
  'install.check.unsupportedDriver': 'This storage type is not supported yet.',
  'install.check.failed': 'The connection failed.',
  'install.check.serverSays': 'Server message: {message}',

  // Step 3: institution and theme
  'install.institution.title': 'Institution identity & starting theme',
  'install.institution.subtitle':
    "Your portal's name, address and look. All of it can be refined later in the Theme Studio.",
  'install.institution.name': 'Institution or application name',
  'install.institution.namePlaceholder': 'e.g. Nusantara University',
  'install.institution.appUrl': 'Public address of the portal (optional)',
  'install.institution.appUrlHint':
    'Its origin becomes the browser origin the server accepts. Keep it if people reach the portal at the address you are using now.',
  'install.institution.logo': 'Logo (optional)',
  'install.institution.logoHint':
    'PNG, JPEG or WebP, up to 2 MiB. Without a logo the portal uses the elgo-lms mark.',
  'install.institution.logoPreview': 'Logo preview',
  'install.institution.logoRemove': 'Remove',
  'install.institution.presetLegend': 'Theme preset',
  'install.institution.presetHint': 'Includes light and dark mode palettes.',
  'install.institution.paletteAria': '{name} colour palette',

  // Step 4: administrator
  'install.admin.title': 'Main administrator account',
  'install.admin.subtitle':
    'This account holds the System Administrator role and can add everyone else after the installation.',
  'install.admin.fullName': 'Full name',
  'install.admin.email': 'Email',
  'install.admin.password': 'Password',
  'install.admin.passwordHint': 'At least 10 characters, with a letter and a digit or symbol.',
  'install.admin.confirmPassword': 'Confirm password',
  'install.admin.usernameNote':
    "This account's username is {username}. You can sign in with either the email or that username.",

  // Step 5: review and install
  'install.review.title': 'Review & install',
  'install.review.subtitle': 'Check everything before installing. Passwords are never shown.',
  'install.review.language': 'Language',
  'install.review.database': 'PostgreSQL',
  'install.review.redis': 'Redis',
  'install.review.storage': 'Storage',
  'install.review.fromEnv': 'From the server environment',
  'install.review.passwordSet': 'with a password',
  'install.review.noPassword': 'no password',
  'install.review.redisDb': 'DB {db}',
  'install.review.localDisk': 'Local disk · {dir}',
  'install.review.s3Endpoint': 'S3 endpoint',
  'install.review.s3EndpointAws': 'AWS S3 (default)',
  'install.review.s3Region': 'S3 region',
  'install.review.s3Bucket': 'S3 bucket',
  'install.review.s3Prefix': 'S3 prefix',
  'install.review.institutionName': 'Name',
  'install.review.appUrl': 'Public address',
  'install.review.notSet': 'Not set',
  'install.review.preset': 'Theme preset',
  'install.review.logo': 'Logo',
  'install.review.noLogo': 'No logo',
  'install.review.adminName': 'Name',
  'install.review.adminEmail': 'Email',
  'install.review.username': 'Username',
  'install.review.edit': 'Edit',
  'install.review.editAria': 'Edit {section}',
  'install.review.secretsNote':
    'The JWT key and the file-signing key are generated for you and saved with these settings in elgo.yaml (mode 0600) on the server.',
  'install.review.install': 'Install elgo-lms',
  'install.review.installing': 'Installing…',
  'install.review.installingNote':
    'Creating tables, the account and the configuration. This can take up to a minute, so keep this page open.',

  // Done
  'install.done.title': 'elgo-lms is installed',
  'install.done.body':
    'The server switched to the application without a restart. Sign in with the administrator account you just created.',
  'install.done.account': 'Administrator account',
  'install.done.backupNote':
    "Keep a backup of elgo.yaml from the server somewhere safe: it holds this installation's secret keys.",
  'install.done.signIn': 'Go to the application',

  // Errors
  'install.error.invalidToken': "The setup token does not match. Check the server's terminal log again.",
  'install.error.tokenRejected':
    'The server no longer accepts this token, perhaps because it restarted. Enter the latest token from the terminal log.',
  'install.error.rateLimited':
    'Too many failed attempts from this device. Wait a few minutes, then try again.',
  'install.error.network':
    'The server cannot be reached. Make sure the backend is still running, then try again.',
  'install.error.validation': 'The server rejected some fields. Check the highlighted fields.',
  'install.error.alreadyInstalled':
    'This database already holds an elgo-lms installation. Choose an empty database.',
  'install.error.inProgress': 'Another installation is in progress. Wait for it to finish.',
  'install.error.connectionFailed':
    'A connection failed as the installation started. Test the database & service settings again.',
  'install.error.unexpected': 'Something unexpected went wrong. Try again.',

  // Client-side validation
  'install.validation.required': 'Required.',
  'install.validation.host': 'Use a host name or an IP address.',
  'install.validation.port': 'Use a port between 1 and 65535.',
  'install.validation.identifier': 'At most 63 characters.',
  'install.validation.redisAddr': 'Use host:port, such as 127.0.0.1:6379.',
  'install.validation.redisDb': 'Use a number from 0 to 255.',
  'install.validation.tooLong': 'At most {max} characters.',
  'install.validation.url': 'Use a full http:// or https:// address.',
  'install.validation.email': 'Enter a valid email address.',
  'install.validation.password': 'At least 10 characters, with a letter and a digit or symbol.',
  'install.validation.passwordMismatch': 'The passwords do not match.',
  'install.validation.logoType': 'Use a PNG, JPEG or WebP file.',
  'install.validation.logoSize': 'The logo must be at most 2 MiB.',
  'install.validation.bucket':
    'Use 1–63 letters, digits, dots, underscores or hyphens (without “..”).',
  'install.validation.region': 'Use 1–64 letters, digits or hyphens.',
  'install.validation.prefix':
    'Use alphanumeric segments separated by “/” without “..” or leading dots.',
}
