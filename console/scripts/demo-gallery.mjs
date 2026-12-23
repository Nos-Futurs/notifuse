import { build } from 'esbuild'
import { writeFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'

const bundle = await build({
  entryPoints: [fileURLToPath(new URL('../src/components/templates/starters.ts',import.meta.url))],
  write: false, bundle: true, format: 'esm'
})
const { starters } = await import('data:text/javascript;base64,' + Buffer.from(bundle.outputFiles[0].contents).toString('base64'))
const examples = {
  newsletter: 'newsletter-weekly',
  announcement: 'newsletter-weekly-v2',
  welcome: 'welcome-email',
  password: 'password-reset'
}
const result = []
for (const default_language of ['en','fr','es']) {
  for (const model of starters({name:'Atlas',settings:{default_language}})) {
    if (!Object.hasOwn(examples,model.id)) continue
    result.push({id:examples[model.id],language:default_language,category:model.category,title:model.title,tree:model.create(),data:model.testData})
  }
}
await writeFile(new URL('../../internal/service/demo_gallery.json',import.meta.url),JSON.stringify(result,null,2)+'\n')
