import { Link, useParams, useSearchParams } from 'react-router-dom'
import { useProducts } from '../data.js'
import ProductCard from '../components/ProductCard.jsx'
import Loading from '../components/Loading.jsx'
import Title from '../components/Title.jsx'
import NotFound from './NotFound.jsx'

export const NAMES = { bohnen: 'Kaffeebohnen', espresso: 'Espresso', zubehoer: 'Zubehör' }

export default function Category() {
  const { cat } = useParams()
  const [params] = useSearchParams()
  const products = useProducts()
  if (!NAMES[cat]) return <NotFound />

  const sort = params.get('sort') ?? 'name'
  const q = (params.get('q') ?? '').toLowerCase()
  const list = products
    ?.filter((p) => (q ? p.name.toLowerCase().includes(q) : p.category === cat))
    .sort((a, b) => (sort === 'preis' ? a.price - b.price : a.name.localeCompare(b.name, 'de')))

  return (
    <>
      <Title>{NAMES[cat]}</Title>
      <h1>{q ? `Suche: ${params.get('q')}` : NAMES[cat]}</h1>
      {/* Query-string links: same page, other order. The crawler should not count them as new pages. */}
      <p className="sort">
        Sortieren:{' '}
        <Link to="?sort=name" aria-current={sort === 'name' ? 'true' : undefined}>Name</Link>{' · '}
        <Link to="?sort=preis" aria-current={sort === 'preis' ? 'true' : undefined}>Preis</Link>
      </p>
      {list ? (
        list.length ? (
          <div className="grid">{list.map((p) => <ProductCard key={p.slug} p={p} level={2} />)}</div>
        ) : <p>Keine Produkte gefunden.</p>
      ) : <Loading what="Produkte" />}
    </>
  )
}
