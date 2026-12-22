// Support existing newsletter forms which POST JSON using fetch.
(() => {
  const script = document.currentScript
  const {sitekey, workspace} = script.dataset
  const origin = new URL(script.src).origin
  const widgets = new Map()
  let active
  function mount() {
    document.querySelectorAll('.newsletter-form form, form[data-notifuse], form:has(input[type="email"]):not(:has(input[type="password"]))').forEach(form => {
      if (widgets.has(form)) return
      const host = document.createElement('div')
      form.insertAdjacentElement('afterend', host)
      const id = window.turnstile.render(host, {
        sitekey, action: 'subscribe', size: 'flexible', appearance: 'interaction-only'
      })
      widgets.set(form, id)
      form.addEventListener('submit', () => {active = form}, true)
    })
  }
  function load() {
    if (window.turnstile) return window.turnstile.ready(mount)
    const api = document.createElement('script')
    api.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
    api.onload = () => window.turnstile.ready(mount)
    document.head.appendChild(api)
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', load, {once:true})
  else load()
  const send = window.fetch.bind(window)
  window.fetch = async (target, options) => {
    if (typeof options?.body !== 'string' || options.method?.toUpperCase() !== 'POST') return send(target, options)
    const url = new URL(target instanceof Request ? target.url : target, document.baseURI)
    if (url.origin !== origin || url.pathname !== '/subscribe') return send(target, options)
    let data
    try { data = JSON.parse(options.body) } catch { return send(target, options) }
    if (data?.workspace_id !== workspace || data.bot_protection_token) return send(target, options)
    const form = active || (widgets.size === 1 && widgets.keys().next().value)
    const widget = widgets.get(form)
    if (widget === undefined) return send(target, options)
    data.bot_protection_token = window.turnstile.getResponse(widget)
    data.honeypot ||= form.elements.honeypot?.value || ''
    try {
      return await send(target, {...options, body: JSON.stringify(data)})
    } finally {
      window.turnstile.reset(widget)
    }
  }
})()
