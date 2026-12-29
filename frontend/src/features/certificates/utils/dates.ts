/**
 * For `completion_date`, a calendar day without a time. It parses as midnight
 * UTC, so it is also shown in UTC: west of Greenwich it would otherwise become
 * the day before the one printed on the certificate.
 */
export const DAY_FORMAT: Intl.DateTimeFormatOptions = {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
  timeZone: 'UTC',
}

/** For moments such as `issued_at`, shown in the reader's own time zone. */
export const TIMESTAMP_FORMAT: Intl.DateTimeFormatOptions = {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
}
