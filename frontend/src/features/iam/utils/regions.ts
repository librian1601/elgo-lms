import { getLocaleBcp47 } from '../../../core/i18n/index.ts'
import type { SiteLocale } from '../../../core/i18n/index.ts'

/**
 * The 249 ISO 3166-1 alpha-2 codes the server accepts (the same list as
 * backend/internal/modules/iam/countries.go). Their names come from the
 * browser, in the interface's language, so no country names ship here.
 */
const ISO_COUNTRIES =
  'AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW'

export const UTC_TIMEZONE = 'UTC'

export interface RegionOption {
  readonly value: string
  readonly label: string
}

function compare(locale: SiteLocale) {
  let collator: Intl.Collator
  try {
    collator = new Intl.Collator(getLocaleBcp47(locale))
  } catch {
    collator = new Intl.Collator('id-ID')
  }
  return (a: RegionOption, b: RegionOption) => collator.compare(a.label, b.label)
}

/** The countries, named and sorted in locale. */
export function countryOptions(locale: SiteLocale): readonly RegionOption[] {
  let names: Intl.DisplayNames | null = null
  try {
    names = new Intl.DisplayNames([getLocaleBcp47(locale)], { type: 'region' })
  } catch {
    // An old browser without region names lists the codes.
  }
  return ISO_COUNTRIES.split(' ')
    .map((code) => ({ value: code, label: names?.of(code) ?? code }))
    .sort(compare(locale))
}

/**
 * The IANA time zones of the browser, UTC first. A zone the user already has
 * stays listed even if this browser does not know it.
 */
export function timezoneOptions(current: string): readonly RegionOption[] {
  const zones = new Set<string>(Intl.supportedValuesOf('timeZone'))
  zones.delete(UTC_TIMEZONE)
  if (current !== '' && current !== UTC_TIMEZONE) {
    zones.add(current)
  }
  const sorted = [...zones].sort((a, b) => a.localeCompare(b, 'en'))
  return [UTC_TIMEZONE, ...sorted].map((zone) => ({ value: zone, label: zone.replaceAll('_', ' ') }))
}
