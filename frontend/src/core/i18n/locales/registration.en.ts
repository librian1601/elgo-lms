import type { RegistrationTranslationDictionary } from './registration.id.ts'

export const registrationEnMessages: RegistrationTranslationDictionary = {
  // Sign-in page
  'auth.emailNotVerified':
    'Your email address is not verified yet. Open the link in the verification email, or ask for a new one.',
  'auth.pendingApproval':
    'An administrator is reviewing your account. You will get an email once it is approved.',
  'auth.accountRejected':
    'Your registration was not approved. Contact a portal administrator if you think this is a mistake.',
  'auth.noAccount': 'No account yet?',
  'auth.registerLink': 'Register now',
  'auth.haveAccount': 'Already have an account?',
  'auth.goToSignIn': 'Sign in',
  'auth.backToSignIn': 'Back to sign-in',
  'auth.forgotPasswordLink': 'Forgot password?',
  'auth.or': 'or',
  'auth.continueWithGoogle': 'Continue with Google',
  'auth.continueWithProvider': 'Continue with {name}',
  'auth.signInMethodAria': 'Choose sign-in method',
  'auth.localAccountTab': 'Local account',
  'auth.ldapUsernameLabel': 'Directory username or email',
  'auth.ldapUsernamePlaceholder': 'Enter your directory username…',
  'auth.ldap.invalidCredentials': 'The directory username or password is incorrect.',
  'auth.ldap.disabled': 'Signing in via LDAP / Active Directory is currently disabled.',
  'auth.ldap.unavailable':
    'The LDAP directory server cannot be reached right now. Try again shortly.',
  'auth.ldap.registrationClosed':
    'No portal account exists for this directory user, and self-registration is closed. Contact an administrator.',

  // Forgot & reset password
  'auth.forgot.title': 'Forgot password',
  'auth.forgot.subtitle':
    'Enter your account email address to receive a password reset link.',
  'auth.forgot.loading': 'Loading password reset…',
  'auth.forgot.loadError': 'Could not load authentication settings.',
  'auth.forgot.unavailableTitle': 'Password reset is unavailable',
  'auth.forgot.unavailableBody':
    'Portal email delivery is not configured yet, so reset links cannot be sent. Contact a site administrator for assistance.',
  'auth.forgot.submit': 'Send reset link',
  'auth.forgot.submitting': 'Sending…',
  'auth.forgot.sentTitle': 'Check your inbox',
  'auth.forgot.sentBody':
    'If {email} belongs to an active account, a password reset link has been sent. The link is valid for 1 hour.',
  'auth.forgot.sentHint':
    'Can’t find the email? Check your spam folder or contact a portal administrator.',
  'auth.forgot.rateLimited': 'Too many requests. Wait a few minutes and try again.',
  'auth.reset.title': 'Reset password',
  'auth.reset.loading': 'Loading password reset…',
  'auth.reset.subtitle':
    'Choose a new password for your account. All active sessions on other devices will be signed out.',
  'auth.reset.submit': 'Save new password',
  'auth.reset.submitting': 'Saving…',
  'auth.reset.successTitle': 'Password updated',
  'auth.reset.successBody':
    'Your password has been updated and all previous sessions have been signed out. Sign in with your new password.',
  'auth.reset.invalidTitle': 'Reset link is invalid',
  'auth.reset.invalidBody':
    'This link has expired, was already used, or is incomplete. Request a new reset link to continue.',
  'auth.reset.requestNewLink': 'Request a new link',

  // Back from Google
  'oauth.title': 'Sign in with Google',
  'oauth.completing': 'Completing sign-in…',
  'oauth.cancelled': 'Signing in with Google was cancelled.',
  'oauth.sessionFailed':
    'Google confirmed your account, but the portal session could not be opened yet. Try again in a moment.',
  'oauth.pendingTitle': 'Waiting for approval',
  'oauth.pendingBody':
    'Your Google account is registered and waiting for an administrator to approve it. Once it is approved, sign in with Google again.',
  'oauth.errorTitle': 'Could not sign in',
  'oauth.error.disabled':
    'Signing in with Google is not available on this portal at the moment. Use your email or username.',
  'oauth.error.unavailable':
    'Signing in with Google cannot be reached at the moment. Try again in a little while.',
  'oauth.error.failed':
    'Signing in with Google did not work. Try again, or contact a portal administrator if it keeps failing.',
  'oauth.error.invalidState':
    'This sign-in has expired, was already used, or was started in another browser. Start again from the sign-in page.',
  'oauth.error.emailUnverified':
    'The email address of your Google account is not verified. Verify it at Google first, then try again.',
  'oauth.error.registrationClosed':
    'There is no portal account with this Google email address, and self-registration is not open. Contact a portal administrator if you need an account.',
  'oauth.error.domain':
    'Registration is only for email addresses of certain domains. Choose a Google account of an allowed domain.',
  'oauth.error.identityConflict':
    'The portal account with this email address is already linked to another external identity. Contact a portal administrator.',
  'oauth.error.oidcDisabled': 'Generic OIDC sign-in is not available on this portal at the moment.',
  'oauth.error.oidcUnavailable':
    'The OIDC identity provider cannot be reached right now. Try again in a moment.',
  'oauth.error.oidcFailed':
    'OIDC authentication did not succeed. Try again or contact a portal administrator.',
  'oauth.error.casDisabled': 'CAS SSO sign-in is not available on this portal at the moment.',
  'oauth.error.casUnavailable':
    'The CAS authentication server cannot be reached right now. Try again in a moment.',
  'oauth.error.casFailed':
    'CAS authentication did not succeed. Try again or contact a portal administrator.',
  'oauth.error.invalidTicket':
    'This CAS ticket is invalid or has expired. Start again from the sign-in page.',
  'oauth.error.providerError':
    'The identity provider returned an authentication error. Try again or contact an administrator.',

  // Asking for another verification email
  'resend.action': 'Resend verification email',
  'resend.sending': 'Sending…',
  'resend.emailHint': 'The address you registered with.',
  'resend.sent':
    'If {email} is registered and not verified yet, a new link is on its way. Check your spam folder too.',
  'resend.rateLimited': 'Too many requests. Wait a few minutes, then try again.',

  // Registration page
  'register.title': 'Create an account',
  'register.subtitle': 'Enter your details. We will send a verification link to your email address.',
  'register.googleSubtitle': 'Use your Google account to register on this portal.',
  'register.loading': 'Loading the registration form…',
  'register.loadError': 'The registration form could not be loaded.',
  'register.closedTitle': 'Registration is not open',
  'register.closedBody':
    'The portal does not take self-registrations at the moment. Contact a portal administrator if you need an account.',
  'register.approvalNote': 'A new account can be used once an administrator has approved it.',
  'register.domainNote': 'Registration is only for email addresses at: {domains}.',
  'register.firstNamePlaceholder': 'Enter your first name…',
  'register.lastNamePlaceholder': 'Enter your last name…',
  'register.passwordPlaceholder': 'Create a password…',
  'register.confirmPassword': 'Confirm password',
  'register.confirmPlaceholder': 'Repeat the password…',
  'register.submit': 'Register',
  'register.submitting': 'Registering…',
  'register.noEmailYet': 'No verification email yet?',
  'register.error.required': 'This field is required.',
  'register.error.nameLength': 'At most 100 characters.',
  'register.error.username': 'Use 3–64 letters, digits, dots, underscores or hyphens.',
  'register.error.email': 'Enter a valid email address.',
  'register.error.domain': 'Use an email address of an allowed domain.',
  'register.error.password': 'Use 8 to 128 characters.',
  'register.error.passwordMismatch': 'The confirmation does not match the password.',
  'register.error.emailTaken': 'This email address is already registered.',
  'register.error.usernameTaken': 'This username is already in use. Choose another.',
  'register.error.conflict':
    'Another account has just taken this username or email. Change it and try again.',
  'register.error.delivery':
    'The verification email could not be sent, so no account was created. Check your email address, or try again later.',

  // After registering
  'register.sentTitle': 'Check your inbox',
  'register.sentBody':
    'We sent a verification link to {email}. Open it within 24 hours to activate your account.',
  'register.sentApprovalNote':
    'After you verify your email, an administrator reviews your account before you can use it.',
  'register.sentHelp': 'Can’t find the email? Check your spam folder, or have it sent again.',

  // Verification page
  'verify.title': 'Email verification',
  'verify.checking': 'Verifying your email address…',
  'verify.activeTitle': 'Email verified',
  'verify.activeBody': 'Your account is active. Sign in to start learning.',
  'verify.signInNow': 'Sign in now',
  'verify.pendingTitle': 'Email verified, waiting for approval',
  'verify.pendingBody':
    'An administrator is reviewing your account. You will get an email once it is approved.',
  'verify.rejectedTitle': 'Registration not approved',
  'verify.invalidTitle': 'This link does not work',
  'verify.invalidBody':
    'The link has expired, was already used, or is incomplete. If your email is already verified, you can sign in. If not, ask for a new link.',
  'verify.requestTitle': 'Request a verification email',
  'verify.requestBody': 'Enter your email address to get a new verification link.',
  'verify.failedTitle': 'Not verified yet',
  'verify.failedBody': 'Something went wrong while verifying your email address. Try again shortly.',

  // Email (SMTP) settings
  'admin.smtp.loading': 'Loading email settings…',
  'admin.smtp.loadError': 'The email settings could not be loaded.',
  'admin.smtp.saveError': 'The email settings could not be saved.',
  'admin.smtp.saved': 'Email settings saved.',
  'admin.smtp.enabled': 'Enable SMTP',
  'admin.smtp.enabledHint':
    'While this is off, the portal sends no email and self-registration cannot open.',
  'admin.smtp.serverHeading': 'Server',
  'admin.smtp.host': 'Host',
  'admin.smtp.hostPlaceholder': 'Enter a host name or IP address…',
  'admin.smtp.port': 'Port',
  'admin.smtp.encryption': 'Encryption',
  'admin.smtp.encryptionStarttls': 'STARTTLS',
  'admin.smtp.encryptionTls': 'TLS',
  'admin.smtp.encryptionNone': 'No encryption',
  'admin.smtp.encryptionStarttlsHint':
    'The connection is upgraded to TLS before signing in, usually on port 587.',
  'admin.smtp.encryptionTlsHint': 'Encrypted from the start of the connection, usually on port 465.',
  'admin.smtp.encryptionNoneHint':
    'Emails travel in the open. Use this only for a server on the same machine.',
  'admin.smtp.signInHeading': 'Server account',
  'admin.smtp.username': 'Username',
  'admin.smtp.usernameHint': 'Leave empty if the server needs no sign-in.',
  'admin.smtp.password': 'Password',
  'admin.smtp.passwordHint': 'Stored encrypted and never shown again.',
  'admin.smtp.passwordStored': 'Password stored',
  'admin.smtp.passwordChange': 'Change',
  'admin.smtp.passwordRemove': 'Remove',
  'admin.smtp.passwordRemoving': 'The password will be removed on saving',
  'admin.smtp.passwordKeep': 'Keep the stored password',
  'admin.smtp.senderHeading': 'Sender',
  'admin.smtp.fromName': 'Sender name',
  'admin.smtp.fromNamePlaceholder': 'Enter a sender name…',
  'admin.smtp.fromNameHint': 'Leave empty to use the portal’s name.',
  'admin.smtp.fromAddress': 'Sender email',
  'admin.smtp.fromAddressPlaceholder': 'Enter the sender’s email address…',
  'admin.smtp.testTitle': 'Send a test email',
  'admin.smtp.testHint': 'Uses the saved settings, even while SMTP is off.',
  'admin.smtp.testTo': 'Send to',
  'admin.smtp.testSubmit': 'Send test email',
  'admin.smtp.testSending': 'Sending…',
  'admin.smtp.testSaveFirst': 'Save your changes before testing.',
  'admin.smtp.testNeedsServer': 'Save a host and a sender email before testing.',
  'admin.smtp.testSuccess':
    'The SMTP server accepted the email for {email}. Check the inbox and the spam folder.',
  'admin.smtp.testFailedTitle': 'The test email was not sent',
  'admin.smtp.testServerReply': 'Server reply',
  'admin.smtp.testError': 'The test email could not be sent.',
  'admin.smtp.failure.hostNotFound': 'The host was not found. Check how it is spelled.',
  'admin.smtp.failure.connectionFailed':
    'The server refused the connection or cannot be reached. Check the host, port and firewall.',
  'admin.smtp.failure.timeout':
    'The server did not answer within 15 seconds. Check the host, port and encryption.',
  'admin.smtp.failure.starttlsUnsupported':
    'The server does not offer STARTTLS on this port. Try another port or choose TLS.',
  'admin.smtp.failure.tlsFailed':
    'The TLS connection failed. Check the encryption, the port and the server’s certificate.',
  'admin.smtp.failure.insecureAuth':
    'Signing in was stopped because the password would travel unencrypted. Choose STARTTLS or TLS.',
  'admin.smtp.failure.authFailed': 'The server refused the username or password.',
  'admin.smtp.failure.senderRejected': 'The server refused the sender’s address.',
  'admin.smtp.failure.recipientRejected': 'The server refused the recipient’s address.',
  'admin.smtp.failure.messageRejected': 'The server refused the content of the email.',
  'admin.smtp.failure.invalidMessage':
    'The email could not be composed. Check the sender name and the addresses.',
  'admin.smtp.failure.passwordUnreadable':
    'The stored password can no longer be read, usually because JWT_SECRET changed. Enter the password again.',

  // Authentication & registration settings
  'admin.auth.loading': 'Loading registration settings…',
  'admin.auth.loadError': 'The registration settings could not be loaded.',
  'admin.auth.saveError': 'The registration settings could not be saved.',
  'admin.auth.saved': 'Registration settings saved.',
  'admin.auth.modeLegend': 'Self-registration',
  'admin.auth.modeClosed': 'Closed',
  'admin.auth.modeClosedHint': 'Only administrators can create accounts.',
  'admin.auth.modeOpen': 'Open to everyone',
  'admin.auth.modeOpenHint':
    'Anyone can register. The account is active as soon as the email is verified.',
  'admin.auth.modeApproval': 'Needs administrator approval',
  'admin.auth.modeApprovalHint':
    'Anyone can register, but can sign in only after verifying the email and being approved by an administrator.',
  'admin.auth.smtpWarning':
    'SMTP is not active, so verification emails cannot be sent. Registration by email stays closed to visitors until SMTP is enabled.',
  'admin.auth.smtpLink': 'Open the Email (SMTP) settings',
  'admin.auth.domains': 'Allowed email domains (optional)',
  'admin.auth.domainsPlaceholder': 'One domain per line…',
  'admin.auth.domainsHint':
    'Leave empty to allow every domain. Subdomains have to be listed separately.',
  'admin.auth.queueLink': 'See the registrations waiting for approval',
  'admin.auth.googleHeading': 'Sign in with Google (OAuth 2)',
  'admin.auth.googleModes':
    'Follows the self-registration setting above. “Closed” takes only accounts that already exist, “Open to everyone” creates accounts automatically, and “Needs administrator approval” puts new accounts in the approval queue.',
  'admin.auth.googleEnabled': 'Enable Google OAuth 2',
  'admin.auth.googleEnabledHint':
    'Shows the “Continue with Google” button on the sign-in and registration pages.',
  'admin.auth.googleRedirectUri': 'Authorized Redirect URI',
  'admin.auth.googleRedirectHint':
    'Paste this address in the Google Cloud Console, in an OAuth client of the type Web application.',
  'admin.auth.redirectOriginMismatch':
    'Your browser reaches the API at {address}, which differs from the address above. Signing in with {provider} will fail until API_ORIGIN in the server configuration matches.',
  'admin.auth.googleCopy': 'Copy',
  'admin.auth.googleCopied': 'Copied',
  'admin.auth.googleCopyFailed':
    'Could not copy automatically. The address is selected, so you can copy it yourself.',
  'admin.auth.googleClientId': 'Google Client ID',
  'admin.auth.googleClientIdPlaceholder': 'Enter the Client ID…',
  'admin.auth.googleClientSecret': 'Google Client Secret',
  'admin.auth.googleSecretHint': 'Stored encrypted and never shown again.',
  'admin.auth.googleSecretStored': 'Secret stored',
  'admin.auth.googleSecretRemoving': 'The secret will be removed on saving',
  'admin.auth.googleSecretKeep': 'Keep the stored secret',
  'admin.auth.googleSecretUnreadable':
    'The stored Client Secret can no longer be read, usually because JWT_SECRET has changed. Signing in with Google is inactive until you enter it again.',
  'admin.auth.googleIdMissing': 'Enter the Client ID to enable Google.',
  'admin.auth.googleSecretMissing': 'Enter the Client Secret to enable Google.',
  'admin.auth.validationError': 'Please review the highlighted fields before saving.',
  'admin.auth.tabsAria': 'Choose authentication provider',
  'admin.auth.tabRegistration': 'Self-Registration',
  'admin.auth.tabGoogle': 'Google OAuth 2',
  'admin.auth.tabOidc': 'Generic OIDC',
  'admin.auth.tabLdap': 'LDAP / AD',
  'admin.auth.tabCas': 'CAS',
  'admin.auth.displayName': 'Button display name',
  'admin.auth.errInvalidUrl': 'Enter a valid http:// or https:// URL without spaces or query parameters.',
  'admin.auth.attrMappingHeading': 'User attribute mapping',
  'admin.auth.attrEmail': 'Email attribute',
  'admin.auth.attrFirstName': 'First name attribute',
  'admin.auth.attrLastName': 'Last name attribute',

  // Generic OIDC settings
  'admin.auth.oidcHeading': 'Generic OpenID Connect (OIDC)',
  'admin.auth.oidcDesc':
    'Connect Microsoft Entra ID, Keycloak, Google Workspace, Okta, or any OIDC 1.0 provider using PKCE (S256) and JWKS verification.',
  'admin.auth.oidcEnabled': 'Enable Generic OIDC',
  'admin.auth.oidcEnabledHint': 'Shows the OIDC SSO button on the sign-in and registration pages.',
  'admin.auth.oidcSecretUnreadable':
    'The stored OIDC Client Secret can no longer be decrypted (usually because JWT_SECRET changed). Re-enter or clear the secret.',
  'admin.auth.oidcRedirectUri': 'OIDC Redirect URI',
  'admin.auth.oidcRedirectHint':
    'Register this exact Redirect URI in your identity provider’s OIDC application.',
  'admin.auth.oidcScopes': 'Scopes',
  'admin.auth.oidcScopesHint': 'Space-separated scopes; must include openid.',
  'admin.auth.oidcIssuerUrl': 'Issuer URL',
  'admin.auth.oidcIssuerHint':
    'Base issuer URL serving /.well-known/openid-configuration (without a trailing slash).',
  'admin.auth.oidcClientId': 'Client ID',
  'admin.auth.oidcClientSecret': 'Client Secret (optional for public PKCE clients)',
  'admin.auth.oidcSecretHint': 'Stored encrypted with AES-256-GCM and never shown again.',
  'admin.auth.oidcIssuerMissing': 'Enter the Issuer URL to enable Generic OIDC.',
  'admin.auth.oidcClientIdMissing': 'Enter the Client ID to enable Generic OIDC.',
  'admin.auth.oidcScopesMissingOpenid': 'Scopes must include openid.',
  'admin.auth.oidcTestTitle': 'Test OIDC Connection',
  'admin.auth.oidcTestHint':
    'Verifies OIDC Discovery and JWKS signing keys using the currently saved settings.',
  'admin.auth.oidcTestAction': 'Test OIDC Connection',
  'admin.auth.oidcTestNeedsIssuer': 'Save an Issuer URL before testing.',
  'admin.auth.oidcTestSuccess': 'OIDC Discovery & JWKS verified successfully.',
  'admin.auth.oidcTestFailed': 'OIDC connection test failed.',

  // LDAP / Active Directory settings
  'admin.auth.ldapHeading': 'LDAP / Active Directory',
  'admin.auth.ldapDesc':
    'Allow institutional members to sign in with directory credentials. Search filters escape user input automatically to prevent LDAP injection.',
  'admin.auth.ldapEnabled': 'Enable LDAP / Active Directory',
  'admin.auth.ldapEnabledHint': 'Shows the institutional directory sign-in tab on the login page.',
  'admin.auth.ldapPasswordUnreadable':
    'The stored LDAP Bind Password can no longer be decrypted (usually because JWT_SECRET changed). Re-enter or clear the password.',
  'admin.auth.ldapHost': 'LDAP Host',
  'admin.auth.ldapPort': 'Port',
  'admin.auth.ldapEncryption': 'Connection encryption',
  'admin.auth.ldapEncLdaps': 'LDAPS (TLS from start, usually port 636)',
  'admin.auth.ldapEncStarttls': 'StartTLS (usually port 389)',
  'admin.auth.ldapEncNone': 'No encryption (trusted local network only)',
  'admin.auth.ldapTlsSkipVerify': 'Skip TLS certificate verification',
  'admin.auth.ldapTlsSkipVerifyHint':
    'Enable only if your directory uses a self-signed certificate on an internal network.',
  'admin.auth.ldapTlsSkipVerifyWarning':
    'Security warning: skipping TLS certificate verification exposes credentials to Man-in-the-Middle attacks. Install a trusted CA certificate in production.',
  'admin.auth.ldapDirectoryHeading': 'Service Bind & Directory Search',
  'admin.auth.ldapDirectoryDesc':
    'Service Bind DN is optional for searching; user passwords are always verified by re-binding as the discovered user DN.',
  'admin.auth.ldapBindDn': 'Bind DN (optional)',
  'admin.auth.ldapBindDnHint': 'Leave empty if your directory permits anonymous user search.',
  'admin.auth.ldapBindPassword': 'Bind Password',
  'admin.auth.ldapBaseDn': 'Base DN',
  'admin.auth.ldapUserFilter': 'User search filter',
  'admin.auth.ldapUserFilterHint':
    'Must contain the {{username}} placeholder, escaped automatically per RFC 4515.',
  'admin.auth.ldapAttrId': 'Permanent ID attribute (falls back to DN)',
  'admin.auth.ldapAttrUsername': 'Username attribute',
  'admin.auth.ldapHostMissing': 'Enter the LDAP host to enable LDAP.',
  'admin.auth.ldapPortInvalid': 'Port must be a whole number between 1 and 65535.',
  'admin.auth.ldapBaseDnMissing': 'Enter the Base DN to enable LDAP.',
  'admin.auth.ldapFilterMissingToken': 'User filter must include the {{username}} placeholder.',
  'admin.auth.ldapTestTitle': 'Test LDAP Connection',
  'admin.auth.ldapTestHint':
    'Verifies TCP/TLS connectivity, service account bind, and Base DN lookup using saved settings.',
  'admin.auth.ldapTestAction': 'Test LDAP Connection',
  'admin.auth.ldapTestNeedsConfig': 'Save the Host, Base DN, and user filter before testing.',
  'admin.auth.ldapTestSuccess': 'LDAP connection, bind, and Base DN verified.',
  'admin.auth.ldapTestFailed': 'LDAP connection test failed.',

  // CAS settings
  'admin.auth.casHeading': 'CAS (Central Authentication Service)',
  'admin.auth.casDesc':
    'Centralized campus CAS 2.0 / 3.0 SSO with server-to-server ticket validation and strict anti-XXE XML parsing.',
  'admin.auth.casEnabled': 'Enable CAS SSO',
  'admin.auth.casEnabledHint': 'Shows the CAS SSO button on the sign-in and registration pages.',
  'admin.auth.casCallbackUri': 'Service Callback URL',
  'admin.auth.casCallbackHint':
    'Register this exact callback URL in your CAS server’s authorized service registry.',
  'admin.auth.casVersion': 'CAS protocol version',
  'admin.auth.casVersion30': 'CAS 3.0 (/p3/serviceValidate + attributes)',
  'admin.auth.casVersion20': 'CAS 2.0 (/serviceValidate)',
  'admin.auth.casBaseUrl': 'CAS Base URL',
  'admin.auth.casBaseUrlHint': 'Example: https://sso.campus.edu/cas (without /login).',
  'admin.auth.casBaseUrlMissing': 'Enter the CAS Base URL to enable CAS.',
  'admin.auth.casEmailFallback': 'Fallback email domain (optional)',
  'admin.auth.casEmailFallbackHint':
    'Used to derive <username>@<domain> when CAS (e.g. CAS 2.0) does not release an email attribute.',

  // Approval queue on the user list
  'users.tabsAria': 'Filter users by approval status',
  'users.tabAll': 'All users',
  'users.tabPending': 'Waiting for approval',
  'users.tabPendingCount': '{count} accounts waiting for approval',
  'users.statusPending': 'Waiting for approval',
  'users.statusRejected': 'Rejected',
  'users.statusUnverified': 'Email not verified',
  'users.emailVerified': 'Email verified',
  'users.emailUnverified': 'Email not verified',
  'users.emptyPending': 'No accounts are waiting for approval.',
  'users.approve': 'Approve',
  'users.approveAria': 'Approve {name}',
  'users.approving': 'Approving…',
  'users.reject': 'Reject',
  'users.rejectAria': 'Reject {name}',
  'users.rejecting': 'Rejecting…',
  'users.approve.title': 'Approve without a verified email?',
  'users.approve.body':
    '{name} has not proved that {email} is theirs. If you approve now, the address is marked as verified on your word.',
  'users.approve.submit': 'Approve and mark as verified',
  'users.approve.error': 'The account could not be approved.',
  'users.approve.done': '{name} was approved, and {email} was notified.',
  'users.approve.doneNoEmail':
    '{name} was approved, but the notification email was not sent. Let the user know directly.',
  'users.reject.title': 'Reject registration',
  'users.reject.body': '{name} (@{username}) will not be able to sign in.',
  'users.reject.reason': 'Reason (optional)',
  'users.reject.reasonPlaceholder': 'Write why the registration is rejected…',
  'users.reject.reasonHint': 'Included in the email to the applicant.',
  'users.reject.noEmailHint':
    'Kept in the portal only. No email is sent, because the address is not verified.',
  'users.reject.submit': 'Reject registration',
  'users.reject.done': 'The registration of {name} was rejected, and {email} was notified.',
  'users.reject.doneNoEmail': 'The registration of {name} was rejected. No email was sent.',
  'users.approval.alreadyDecided':
    'Another administrator has already approved or rejected this account. The list was reloaded.',
  'users.approval.gone': 'This account was deleted. The list was reloaded.',
  'users.approval.unverified':
    'The email of this account is not verified. The list was reloaded; try approving again.',
}
