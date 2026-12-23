import { getDomain } from 'tldts'

export function visitURL(path: string, domain?: string, website?: string, allowed: string[] = []) {
  if (
    typeof path !== 'string' ||
    !path.startsWith('/') ||
    path.startsWith('//') ||
    path.includes('\\')
  )
    return null
  try {
    const home = website ? new URL(website) : null
    if (domain && !/^[a-z0-9.-]+$/i.test(domain)) return null
    const base = domain ? new URL('https://' + domain) : home
    if (!base || !['https:', 'http:'].includes(base.protocol) || base.username || base.password)
      return null
    const target = new URL(path, base)
    if (target.origin !== base.origin) return null
    const host = target.hostname
    if (host === home?.hostname) return target.href
    return allowed.some((value) => {
      const name = value.toLowerCase().trim()
      if (!name.startsWith('*.')) return host === name
      const suffix = name.slice(2)
      return (
        !!getDomain(suffix, { allowPrivateDomains: true }) &&
        (host === suffix || host.endsWith('.' + suffix))
      )
    })
      ? target.href
      : null
  } catch {
    return null
  }
}
