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
  'install.check.s3RequiredForCluster':
    'Load Balancer and Kubernetes profiles require shared S3-compatible object storage.',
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

  // Deployment Profiles & Cluster Settings
  'install.profile.title': 'Deployment profile',
  'install.profile.description':
    'Choose the topology that will run elgo-lms. Cluster profiles enforce shared storage and reverse-proxy safety across replicas.',
  'install.profile.standalone.title': 'Standalone (Single Server)',
  'install.profile.standalone.desc':
    'One VPS or Linux server with a single binary. Supports both local disk and S3 storage.',
  'install.profile.loadBalancer.title': 'Load Balancer (Multi-Node)',
  'install.profile.loadBalancer.desc':
    'Two or more Linux servers behind Nginx or HAProxy. Requires S3 storage, Trusted Proxies, and outputs a shared elgo.yaml.',
  'install.profile.kubernetes.title': 'Kubernetes (Multi-Pod)',
  'install.profile.kubernetes.desc':
    'Multi-pod Kubernetes cluster. Requires S3 storage, Trusted Proxies, disables auto-migrate, and generates ConfigMap + Secret YAML.',
  'install.storage.clusterS3Required':
    'The {profile} profile requires shared S3-compatible object storage so uploaded files stay consistent across every node or pod.',
  'install.cluster.title': 'Cluster networking & graceful draining',
  'install.cluster.description':
    'Required for multi-node profiles so rate limiters see real client IPs and rolling updates drain active sessions cleanly.',
  'install.cluster.optionalTitle': 'Reverse proxy & drain settings (optional)',
  'install.cluster.trustedProxiesLabel': 'Trusted Proxies (IP or CIDR)',
  'install.cluster.trustedProxiesPlaceholder': '10.0.0.0/8, 172.16.0.0/12',
  'install.cluster.trustedProxiesHint':
    'Separate entries with commas or new lines (e.g. 127.0.0.1/32, ::1/128 for a local proxy, or your Nginx/HAProxy/Ingress subnet CIDRs).',
  'install.cluster.drainDelayLabel': 'Graceful drain delay (seconds)',
  'install.cluster.drainDelayHint':
    'Pause after /readyz flips to 503 on shutdown so load balancers stop routing new traffic (0–60 seconds).',
  'install.cluster.k8sNamespaceLabel': 'Kubernetes namespace',
  'install.cluster.k8sNamespacePlaceholder': 'elgo-lms',
  'install.cluster.k8sNamespaceHint':
    'Valid DNS-1123 label (lowercase letters, digits, hyphens; default: elgo-lms) used in generated ConfigMap & Secret manifests.',

  // Profile Recommendation Assistant, Beginner Guides & Quick Presets
  'install.assistant.title': 'Deployment profile assistant',
  'install.assistant.subtitle':
    'Pick the right topology based on this server’s hardware and your expected peak exam concurrency.',
  'install.assistant.hostChecking': 'Inspecting this server’s hardware…',
  'install.assistant.hostUnavailable':
    'Could not detect host specifications; using conservative baseline estimates.',
  'install.assistant.hostRetry': 'Check again',
  'install.assistant.hostPrefix': 'This server:',
  'install.assistant.hostCpu': '{cores} vCPU',
  'install.assistant.hostRam': '{ram} RAM',
  'install.assistant.hostDisk': '{disk} free disk',
  'install.assistant.runtime.kubernetes': 'Kubernetes',
  'install.assistant.runtime.container': 'Container',
  'install.assistant.runtime.bare_metal': 'VPS / Bare Metal',
  'install.assistant.hostingLabel': 'Server location',
  'install.assistant.hosting.local_lan': 'Local server / school network (LAN)',
  'install.assistant.hosting.cloud_hosting': 'Public hosting / VPS / Cloud',
  'install.assistant.tierLabel': 'Server hardware',
  'install.assistant.tier.standard_pc': 'Standard PC / school lab server',
  'install.assistant.tier.vps_dedicated': 'VPS / Dedicated Server',
  'install.assistant.tier.k8s_cluster': 'Existing Kubernetes cluster',
  'install.assistant.usersLabel': 'Expected concurrent exam takers',
  'install.assistant.usersHint':
    'Peak number of learners taking a quiz or exam at the exact same time.',
  'install.assistant.preset200': '≤ 200',
  'install.assistant.preset500': '500',
  'install.assistant.preset1500': '1,500',
  'install.assistant.preset4000': '4,000+',
  'install.assistant.haLabel': 'Stay online if 1 server fails (High Availability)',
  'install.assistant.haHint':
    'Enable if exams must stay uninterrupted during single-server maintenance or hardware failure.',
  'install.assistant.recommendedLabel': 'Recommended:',
  'install.assistant.recommendedTag': 'Recommended',
  'install.assistant.apply': 'Apply recommendation & defaults',
  'install.assistant.applied': 'Applied',
  'install.assistant.appliedFeedback':
    'Recommended profile and starting defaults (SSL, storage & proxies) have been applied. You can still edit any field below.',
  'install.assistant.comparisonTitle': 'Quick comparison of the 3 profiles',
  'install.assistant.capacityLine':
    'Estimated capacity on this server: ~{capacity} concurrent exam takers.',
  'install.assistant.nodesLine': 'Suggested topology: at least {nodes} active servers/pods.',
  'install.assistant.reason.kubernetes_runtime':
    'This instance is running inside a Kubernetes cluster, so the Kubernetes profile fits best and generates ready-to-apply ConfigMap & Secret YAML.',
  'install.assistant.reason.k8s_cluster_selected':
    'Because you already operate a Kubernetes cluster, the Kubernetes profile fits best and generates ready-to-apply ConfigMap & Secret YAML.',
  'install.assistant.reason.large_scale_kubernetes':
    'Workloads above 3,000 concurrent exam takers fit Kubernetes best so pods can scale out automatically during major exams.',
  'install.assistant.reason.standard_pc_ha_load_balancer':
    'For standard PCs or school lab servers needing High Availability, Load Balancer across 2+ machines is far more practical and reliable than Kubernetes.',
  'install.assistant.reason.standard_pc_scale_load_balancer':
    '{users} concurrent takers exceed one PC’s comfortable capacity (~{capacity}). Use Load Balancer across multiple PCs—much better suited to lab hardware than Kubernetes.',
  'install.assistant.reason.ha_required':
    'Because High Availability is enabled, Load Balancer runs at least 2 servers so learners stay connected if one server goes down.',
  'install.assistant.reason.exceeds_single_node':
    '{users} concurrent takers exceed this single server’s comfortable capacity (~{capacity}), so spreading traffic behind a Load Balancer is recommended.',
  'install.assistant.reason.standalone_sufficient':
    'This server comfortably handles {users} concurrent exam takers. Standalone is the simplest, most affordable setup with no S3 or load balancer required.',
  'install.assistant.tip.low_disk_local_storage':
    'Less than 2 GB of free disk space remains on this server. Expand disk storage or choose S3 object storage before uploading course materials.',
  'install.assistant.tip.undersized_host_for_target':
    'This host alone is undersized for {users} concurrent exam takers. Add peer servers behind a load balancer or upgrade vCPU and RAM.',
  'install.assistant.tip.tight_headroom_host':
    'Your target approaches this server’s comfortable headroom (~{capacity} takers). Consider keeping extra CPU/RAM margin before peak exams.',
  'install.assistant.tip.standard_pc_no_kubernetes':
    'Standard PCs work best as 2+ machines behind a Load Balancer with 1 central server for PostgreSQL, Redis, and MinIO; Kubernetes requires dedicated servers or a managed cluster.',
  'install.assistant.tip.lb_alternative_for_large_scale':
    'Do not run Kubernetes yet? A Load Balancer pool across several larger Linux servers is also a viable option.',
  'install.assistant.tip.prepare_s3_and_proxy':
    'Prepare an S3-compatible bucket (such as MinIO, Cloudflare R2, or AWS S3) and your proxy/load balancer CIDRs below.',
  'install.assistant.tip.standalone_simple_ops':
    'You can scale up to Load Balancer or Kubernetes later whenever your student population grows.',
  'install.assistant.guidance.local_lan_standalone':
    'Local LAN defaults: SSL mode “prefer” suits an internal school network and files can stay on local disk.',
  'install.assistant.guidance.local_lan_load_balancer':
    'Local LAN defaults: run PostgreSQL (SSL “prefer”), Redis, and MinIO (Force Path Style on) on 1 main PC/server, then copy elgo.yaml to peer machines.',
  'install.assistant.guidance.local_lan_kubernetes':
    'On-premise Kubernetes defaults: use SSL “prefer” inside the LAN, MinIO (Force Path Style on), and your LAN proxy CIDR (192.168.0.0/16).',
  'install.assistant.guidance.cloud_hosting_standalone':
    'Cloud/VPS defaults: use SSL “require” to protect PostgreSQL traffic; both local disk and S3/R2 storage are supported.',
  'install.assistant.guidance.cloud_hosting_load_balancer':
    'Cloud/VPS defaults: pair managed PostgreSQL (SSL “require”) and shared Redis with AWS S3 / Cloudflare R2 / Spaces (Force Path Style off).',
  'install.assistant.guidance.cloud_hosting_kubernetes':
    'Cloud Kubernetes defaults: pair managed PostgreSQL (SSL “require”) and shared Redis with AWS S3 / Cloudflare R2 / Spaces and cluster private CIDRs (10.0.0.0/8, 172.16.0.0/12).',

  'install.guide.profileTrigger': 'Need help choosing a profile & filling settings?',
  'install.guide.profileColName': 'Profile',
  'install.guide.profileColBestFor': 'Best for',
  'install.guide.profileColPrepare': 'What to prepare',
  'install.guide.profileStandaloneBestFor':
    'Schools, training centers, or small-to-medium campuses starting on 1 VPS.',
  'install.guide.profileStandalonePrepare':
    '1 Linux server + PostgreSQL + Redis. Local disk storage works out of the box.',
  'install.guide.profileLoadBalancerBestFor':
    'Medium-to-large simultaneous exams or zero-downtime resilience if 1 server fails.',
  'install.guide.profileLoadBalancerPrepare':
    '2+ Linux servers, Nginx or HAProxy in front, shared PostgreSQL & Redis, plus S3 storage.',
  'install.guide.profileKubernetesBestFor':
    'Large or multi-campus institutions already operating a Kubernetes cluster.',
  'install.guide.profileKubernetesPrepare':
    'Kubernetes cluster + Ingress, managed/external PostgreSQL & Redis, and an S3 bucket.',

  'install.guide.s3Trigger': 'Need help filling out this section?',
  'install.guide.s3Intro':
    'S3-compatible storage keeps uploaded files (materials, submissions, logos) in one shared bucket so every server node serves the exact same files.',
  'install.guide.s3Aws':
    'AWS S3: leave Endpoint empty, enter your Region (e.g. ap-southeast-1), Bucket name, and Access/Secret keys. Leave Force Path Style unchecked.',
  'install.guide.s3R2':
    'Cloudflare R2: set Endpoint to https://<account-id>.r2.cloudflarestorage.com, set Region to “auto”, and enter your Bucket and S3 API credentials.',
  'install.guide.s3Minio':
    'MinIO (self-hosted): enter your MinIO server Endpoint, Region “us-east-1”, Bucket name, credentials, and check “Force Path Style”.',

  'install.guide.clusterTrigger': 'Need help filling out this section?',
  'install.guide.clusterTrustedProxies':
    'Trusted Proxies lists the IP addresses or CIDRs of the reverse proxy or load balancer (Caddy, Nginx, HAProxy, Ingress) sitting in front of elgo-lms. Without it, the server only sees the proxy’s IP and login rate limits may group all users together.',
  'install.guide.clusterDrainDelay':
    'Graceful drain delay (default 5 seconds for clusters) gives your load balancer time to stop sending new requests after /readyz flips to 503 during restarts, preventing sudden disconnects for exam takers.',

  'install.cluster.quickPresetsLabel': 'Quick fill:',
  'install.cluster.presetLocalProxy': '+ Proxy on this server (127.0.0.1/32)',
  'install.cluster.presetPrivateNetwork':
    '+ Private network / Docker (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16)',

  'install.review.deploymentProfile': 'Deployment profile',
  'install.review.trustedProxies': 'Trusted proxies',
  'install.review.drainDelay': 'Graceful drain delay',
  'install.review.drainDelayValue': '{seconds} seconds',
  'install.review.k8sNamespace': 'Kubernetes namespace',
  'install.review.secretsNoteLoadBalancer':
    '256-bit JWT and file-signing keys are generated automatically and saved to elgo.yaml (mode 0600). On completion you receive a one-time copy to deploy onto your peer nodes.',
  'install.review.secretsNoteKubernetes':
    '256-bit JWT and file-signing keys are generated automatically with AUTO_MIGRATE=false. On completion you receive one-time configmap.yaml and secret.yaml manifests ready for your cluster.',

  'install.done.artifactsTitle': 'One-time configuration artifacts',
  'install.done.artifactsWarning':
    'These secrets are shown ONCE in this browser tab’s memory only and are never written to server logs or browser storage. Download or copy every file before leaving.',
  'install.done.k8sReadOnlyNote':
    'This instance did not write elgo.yaml to local disk. Apply the ConfigMap and Secret below to your Kubernetes cluster so replicas boot straight into Live Mode.',
  'install.done.containsSecrets': 'Contains secrets',
  'install.done.nonSensitive': 'Non-sensitive',
  'install.done.copy': 'Copy',
  'install.done.copied': 'Copied',
  'install.done.download': 'Download file',
  'install.done.downloaded': 'Downloaded',
  'install.done.showPreview': 'Show preview',
  'install.done.hidePreview': 'Hide preview',
  'install.done.nextStepsTitle': 'Cluster next steps',
  'install.done.nextStepsLoadBalancer':
    'Copy this elgo.yaml (mode 0600) onto nodes 2, 3, etc. so every instance shares identical JWT_SECRET and STORAGE_SIGNING_SECRET keys, then configure your load balancer using deploy/loadbalancer/ (Nginx or HAProxy).',
  'install.done.nextStepsKubernetes':
    'Store secret.yaml safely (never commit to Git), then apply alongside deploy/k8s/: kubectl apply -f configmap.yaml && kubectl apply -f secret.yaml, followed by deploy/k8s/deployment.yaml.',
  'install.done.leaveDialogTitle': 'Configuration artifacts not saved yet',
  'install.done.leaveDialogDesc':
    'You have not downloaded or copied all one-time configuration files yet. Once you leave this screen, the generated JWT and signing secrets cannot be displayed again.',
  'install.done.leaveDialogStay': 'Stay & download',
  'install.done.leaveDialogProceed': 'Continue to application anyway',

  'install.validation.trustedProxiesRequired':
    'Enter at least one trusted proxy IP or CIDR for multi-node profiles.',
  'install.validation.trustedProxiesInvalid':
    'Invalid IP/CIDR entry: “{value}”. Example: 10.0.0.0/8 or 127.0.0.1/32.',
  'install.validation.trustedProxiesTooMany': 'At most 64 IP/CIDR entries are allowed.',
  'install.validation.drainDelay': 'Enter a whole number between 0 and 60 seconds.',
  'install.validation.k8sNamespace':
    'Use 1–63 lowercase letters, digits, or hyphens (starting and ending with a letter or digit).',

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
