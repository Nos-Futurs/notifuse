import { it, expect } from 'vitest'
import { Editor } from '@tiptap/core'
import { createRichExtensions, createInlineExtensions } from './extensions'
import { pastedMarkup } from './emailMarkup'
import {
  getInitialInlineContent,
  applyFormattingWithNodeSelection,
  handleTextColorChange,
  createLinkWithStyleMerging,
} from './utils'

it('retains authored email elements while editing a paragraph', () => {
  const content = `<h3 style="color:#234567">Title</h3><p class="lead" data-type="intro" id="start" style="text-align:right"><a name="top"></a><a href="#top" id="home" title="Home">Top</a><strong style="font-size:20px">Bold</strong><em style="letter-spacing:1px">Text</em><img src="https://example.org/i" srcset="alt 2x" border="0" align="right" class="pic"></p><table><tr><td>Cell</td></tr></table><p>End</p>`
  const e = new Editor({ extensions: createRichExtensions(), content })
  try {
    e.commands.insertContentAt(e.state.doc.content.size - 1, '!')
    const t = document.createElement('template')
    t.innerHTML = e.getHTML()
    const doc = t.content
    expect(doc.querySelector('h3')?.style.color).toBeTruthy()
    expect(doc.querySelector('#start.lead')?.getAttribute('data-type')).toBe('intro')
    expect(doc.querySelector('a[name=top]')).toBeTruthy()
    expect(doc.querySelector('a#home')?.getAttribute('title')).toBe('Home')
    expect(doc.querySelector('strong')?.style.fontSize).toBe('20px')
    expect(doc.querySelector('em')?.style.letterSpacing).toBe('1px')
    expect(doc.querySelector('img.pic')?.getAttribute('srcset')).toBe('alt 2x')
    expect(doc.querySelector('td')?.textContent).toBe('Cell')
    expect(doc.querySelectorAll('p')).toHaveLength(2)
  } finally {
    e.destroy()
  }
})
it('keeps Liquid and unrelated styles when clearing only text color', () => {
  const e = new Editor({
    extensions: createRichExtensions(),
    content:
      '<p><span id="price" data-v="x" style="color:#123456;font-size:{{ size }}px;background-color:#abcdef">Cost</span></p>',
  })
  try {
    expect(e.getHTML()).toContain('#123456')
    e.commands.selectAll()
    handleTextColorChange(e, '')
    const html = e.getHTML()
    expect(html).toContain('{{ size }}px')
    expect(html).toContain('#abcdef')
    expect(html).toContain('id="price"')
    expect(html).not.toContain('#123456')
  } finally {
    e.destroy()
  }
})
it('types at the caret and inserts link text', () => {
  const e = new Editor({ extensions: createRichExtensions(), content: '<p>First</p>' })
  try {
    e.commands.setTextSelection(6)
    applyFormattingWithNodeSelection(e, () => e.commands.toggleBold())
    e.commands.insertContent('!')
    expect(e.getHTML()).toContain('First<strong>!</strong>')
    createLinkWithStyleMerging(e, 'https://example.org')
    expect(e.getText()).toContain('https://example.org')
  } finally {
    e.destroy()
  }
})
it('flattens button text once and strips pasted metadata and tables', () => {
  const e = new Editor({
    extensions: createInlineExtensions(),
    content: getInitialInlineContent('<div><p>One<br>Two<img src="x"></p></div>'),
  })
  try {
    expect(e.getHTML().match(/One/g)).toHaveLength(1)
    expect(e.getHTML()).toContain('<br>')
    expect(e.getHTML()).toContain('<img')
    expect(pastedMarkup('<table><tr><td id="id" class="c" data-k="v">One</td></tr></table>')).toBe(
      '<p>One</p>',
    )
  } finally {
    e.destroy()
  }
})

it('allows removal of CSS bold and italic without discarding other properties', () => {
  const e = new Editor({
    extensions: createRichExtensions(),
    content: '<p><span style="font-weight:bold;font-style:italic;color:#123456">Text</span></p>',
  })
  try {
    e.commands.selectAll()
    expect(e.isActive('bold')).toBe(true)
    expect(e.isActive('italic')).toBe(true)
    e.commands.toggleBold()
    e.commands.toggleItalic()
    expect(e.getHTML()).not.toMatch(/bold|italic/)
    expect(e.getHTML()).toContain('#123456')
  } finally {
    e.destroy()
  }
})
