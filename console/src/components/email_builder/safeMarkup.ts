import DOMPurify from 'dompurify'

// Isolate display sanitization from the stored template and the raw HTML editor.
export function safeMarkup(source: string) {
  return DOMPurify.sanitize(source, {
    USE_PROFILES: { html: true },
    FORBID_TAGS: [
      'style',
      'form',
      'input',
      'button',
      'textarea',
      'select',
      'meta',
      'base',
      'link',
      'audio',
      'video',
      'object',
      'embed',
      'iframe',
    ],
    FORBID_ATTR: ['srcdoc', 'autofocus', 'is'],
  })
}
