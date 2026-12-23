import { Mark } from '@tiptap/core'
const properties = [
  'color',
  'backgroundColor',
  'fontSize',
  'fontFamily',
  'fontWeight',
  'fontStyle',
  'lineHeight',
  'letterSpacing',
  'textDecoration',
  'textTransform',
  'textAlign',
  'textShadow',
  'verticalAlign',
]
const cssName = (property: string) => property.replace(/[A-Z]/g, (c) => '-' + c.toLowerCase())

// Text Style mark - handles all inline CSS styles
export const TextStyleMark = Mark.create({
  name: 'textStyle',
  priority: 1001, // Higher priority than default marks
  addOptions() {
    return {
      HTMLAttributes: {},
    }
  },
  addAttributes() {
    const attrs: Record<
      string,
      { default: null; rendered: false; parseHTML: (el: HTMLElement) => string | null }
    > = {}
    for (const property of properties) {
      const css = cssName(property)
      attrs[property] = {
        default: null,
        rendered: false,
        parseHTML: (el) => {
          const raw = el.getAttribute('style') ?? ''
          for (const part of raw.split(';').reverse()) {
            const i = part.indexOf(':')
            if (i > 0 && part.slice(0, i).trim().toLowerCase() === css) {
              const value = part.slice(i + 1).trim()
              // The StarterKit marks own these declarations, including their toggles.
              if (property === 'fontWeight' && /^(bold(er)?|[5-9]00)$/i.test(value)) return null
              if (property === 'fontStyle' && value.toLowerCase() === 'italic') return null
              return value
            }
          }
          return property === 'color'
            ? el.getAttribute('color')
            : property === 'fontFamily'
              ? el.getAttribute('face')
              : null
        },
      }
    }
    attrs.style = { default: null, rendered: false, parseHTML: (el) => el.getAttribute('style') }
    return attrs
  },
  parseHTML() {
    return [{ tag: 'span:not([data-inline-doc])' }, { tag: 'font' }]
  },
  renderHTML({ mark, HTMLAttributes }) {
    const { style, ...attrs } = mark.attrs
    const remaining = String(style ?? '')
      .split(';')
      .filter(
        (part) => !properties.some((p) => cssName(p) === part.split(':')[0].trim().toLowerCase()),
      )
    for (const property of properties)
      if (attrs[property]) remaining.push(cssName(property) + ': ' + attrs[property])
    const span = document.createElement('span')
    for (const [key, value] of Object.entries(HTMLAttributes)) {
      if (typeof value === 'string') span.setAttribute(key, value)
    }
    const joined = remaining.filter((part) => part.trim()).join('; ')
    if (joined) span.setAttribute('style', joined)
    return { dom: span, contentDOM: span }
  },
})
