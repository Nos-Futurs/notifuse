const identity = window.INSTANCE_BRANDING ?? {}
export const instance = {
  name: identity.branding_name || 'Notifuse',
  logo: identity.branding_logo_url,
  icon: identity.branding_icon_url,
  background: identity.branding_background_url,
  hideHelp: identity.branding_hide_help_menu,
  custom: !!(identity.branding_name || identity.branding_logo_url)
}

export function Wordmark({small = false}: {small?: boolean}) {
  const image = small ? instance.icon : instance.logo
  if (!image && instance.custom)
    return <strong className="block truncate pr-4 text-base" title={instance.name}>
      {small ? Array.from(instance.name)[0] : instance.name}
    </strong>
  return <img src={image || (small ? '/console/icon.png' : '/console/logo.png')}
    alt={instance.name} style={{height:31, maxWidth:'95%', objectFit:'contain'}} />
}
