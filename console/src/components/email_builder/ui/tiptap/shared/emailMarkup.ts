import { Extension, Node } from '@tiptap/core'
import { safeMarkup } from '../../../safeMarkup'

// A table is one opaque block. The visual editor can move or delete it,
// while source editing owns its rows and cells.
export const EmailTable = Node.create({
  name: 'emailTable',
  group: 'block',
  atom: true,
  isolating: true,
  addAttributes() {
    return {
      markup: {
        default: '',
        rendered: false,
        parseHTML: (element) => safeMarkup(element.outerHTML),
      },
    }
  },
  parseHTML() {
    return [{ tag: 'table' }]
  },
  renderHTML({ node }) {
    const container = document.createElement('template')
    container.innerHTML = safeMarkup(node.attrs.markup)
    return container.content.querySelector('table') ?? document.createElement('table')
  },
})

export const EmailImage = Node.create({
  name: 'emailImage',
  inline: true,
  group: 'inline',
  atom: true,
  addAttributes() {
    return Object.fromEntries(
      [
        'src',
        'alt',
        'width',
        'height',
        'align',
        'border',
        'srcset',
        'sizes',
        'hspace',
        'vspace',
      ].map((key) => [key, { default: null }]),
    )
  },
  parseHTML() {
    return [{ tag: 'img[src]' }]
  },
  renderHTML({ HTMLAttributes }) {
    return ['img', HTMLAttributes]
  },
})

export const NamedAnchor = Node.create({
  name: 'namedAnchor',
  priority: 1100,
  inline: true,
  group: 'inline',
  atom: true,
  addAttributes() {
    return { name: { default: null }, href: { default: null } }
  },
  parseHTML() {
    return [{ tag: 'a[name]:empty' }, { tag: 'a[id]:empty' }]
  },
  renderHTML({ HTMLAttributes }) {
    return ['a', HTMLAttributes]
  },
})

export const EmailAttributes = Extension.create({
  name: 'emailAttributes',
  addGlobalAttributes() {
    return [
      {
        types: [
          'paragraph',
          'heading',
          'bold',
          'italic',
          'underline',
          'strike',
          'link',
          'textStyle',
          'namedAnchor',
          'emailImage',
          'listItem',
          'orderedList',
          'bulletList',
        ],
        attributes: {
          metadata: {
            default: null,
            parseHTML: (el: HTMLElement) =>
              Object.fromEntries(
                Array.from(el.attributes)
                  .filter(
                    (a) =>
                      ['id', 'title', 'class', 'dir', 'lang'].includes(a.name) ||
                      (a.name.startsWith('data-') && a.name !== 'data-inline-doc'),
                  )
                  .map((a) => [a.name, a.value]),
              ),
            renderHTML: (attrs) => attrs.metadata ?? {},
          },
        },
      },
      {
        types: [
          'paragraph',
          'heading',
          'bold',
          'italic',
          'underline',
          'strike',
          'namedAnchor',
          'emailImage',
          'listItem',
          'orderedList',
          'bulletList',
        ],
        attributes: {
          style: { default: null, parseHTML: (el: HTMLElement) => el.getAttribute('style') },
        },
      },
    ]
  },
})

export function pastedMarkup(html: string) {
  const t = document.createElement('template')
  t.innerHTML = safeMarkup(html)
  for (const el of t.content.querySelectorAll('*')) {
    for (const a of Array.from(el.attributes)) {
      if (a.name === 'class' || a.name === 'id' || a.name.startsWith('data-'))
        el.removeAttribute(a.name)
    }
  }
  for (const table of Array.from(t.content.querySelectorAll('table')).reverse()) {
    const paragraphs = Array.from(table.rows, (row) => {
      const p = document.createElement('p')
      for (const cell of row.cells) {
        if (p.hasChildNodes()) p.append(' ')
        p.append(...Array.from(cell.childNodes))
      }
      return p
    })
    table.replaceWith(...paragraphs)
  }
  return t.innerHTML
}
