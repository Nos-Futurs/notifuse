import dayjs from 'dayjs'
import timezone from 'dayjs/plugin/timezone'
import utc from 'dayjs/plugin/utc'
import relativeTime from 'dayjs/plugin/relativeTime'
import localizedFormat from 'dayjs/plugin/localizedFormat'
import customParseFormat from 'dayjs/plugin/customParseFormat'
import isSameOrBefore from 'dayjs/plugin/isSameOrBefore'
import isSameOrAfter from 'dayjs/plugin/isSameOrAfter'
import isToday from 'dayjs/plugin/isToday'
import isBetween from 'dayjs/plugin/isBetween'
import quarterOfYear from 'dayjs/plugin/quarterOfYear'

import 'dayjs/locale/fr'
import 'dayjs/locale/es'
import 'dayjs/locale/de'
import 'dayjs/locale/ca'
import 'dayjs/locale/it'
import 'dayjs/locale/pt-br'
import 'dayjs/locale/ja'

// Extend dayjs with plugins
dayjs.extend(utc)
dayjs.extend(timezone)
dayjs.extend(relativeTime)
dayjs.extend(localizedFormat)
dayjs.extend(customParseFormat)
dayjs.extend(isSameOrBefore)
dayjs.extend(isSameOrAfter)
dayjs.extend(isToday)
dayjs.extend(isBetween)
dayjs.extend(quarterOfYear)

export default dayjs

export function setDateLocale(language: string) {
  dayjs.locale(language.toLowerCase())
  if (typeof document !== 'undefined') document.documentElement.lang = language
}
export function localTimestamp(value: string | Date | number, zone?: string) {
  const instant = dayjs(value)
  if (!instant.isValid()) return '—'
  const requested = zone?.trim() || 'UTC'
  try {
    return instant.tz(requested).format('LLLL') + ' · ' + requested
  } catch {
    return instant.utc().format('LLLL') + ' · UTC'
  }
}
