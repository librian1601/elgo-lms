/** The signed-in user's own certificates. */
export const MY_CERTIFICATES_ROUTE = '/certificates'

/** Public: opened by anyone who scans the QR code on a certificate. */
export const VERIFY_CERTIFICATE_ROUTE = '/certificates/verify'
export const VERIFY_CERTIFICATE_CODE_ROUTE = '/certificates/verify/:code'

export function verifyCertificateRoute(code: string): string {
  return `${VERIFY_CERTIFICATE_ROUTE}/${encodeURIComponent(code)}`
}
