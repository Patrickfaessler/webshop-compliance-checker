// Copies the built index.html into one folder per route (e.g. produkt/kolumbien-huila/index.html), with the
// relative asset paths rewritten for that depth. A plain static server (GitHub Pages, nginx try_files, Go
// FileServer) then answers every deep link with the app, and unknown paths stay real 404s.
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const out = join(here, '../../site/roesterei')
const products = JSON.parse(readFileSync(join(here, '../public/data/products.json'), 'utf8'))

const routes = [
  'kategorie/bohnen', 'kategorie/espresso', 'kategorie/zubehoer',
  ...products.map((p) => `produkt/${p.slug}`),
  'warenkorb', 'kasse', 'impressum', 'datenschutz', 'agb', 'ruecksendung', 'ueber-uns',
]

const html = readFileSync(join(out, 'index.html'), 'utf8')
for (const r of routes) {
  const up = '../'.repeat(r.split('/').length)
  const page = html.replaceAll('"./', `"${up}`)
  mkdirSync(join(out, r), { recursive: true })
  writeFileSync(join(out, r, 'index.html'), page)
}
console.log(`static routes: ${routes.length} folders written`)
