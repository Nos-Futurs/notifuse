import { expect, test } from 'vitest'
import type { Workspace } from '../../services/api/workspace'
import { starters } from './starters'
test.each(['fr-FR', 'en', 'it', 'ca', 'es', 'de', 'pt-BR', 'ja'])(
  'localized visual templates %s',
  (default_language) => {
    const all = starters({ name: 'Atlas', settings: { default_language } } as Workspace)
    expect(all).toHaveLength(16)
    expect(new Set(all.map((x) => x.title)).size).toBe(16)
    for (const model of all) {
      const tree = model.create()
      expect(tree.type).toBe('mjml')
      expect(tree).not.toBe(model.create())
      expect(JSON.stringify(tree)).toContain(model.body)
      if (model.category === 'marketing')
        expect(JSON.stringify(tree)).toContain('{{ unsubscribe_url }}')
    }
  },
)
