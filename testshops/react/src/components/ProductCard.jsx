import { Link } from 'react-router-dom'
import { asset } from '../base.js'
import { euro } from '../data.js'

export default function ProductCard({ p, level = 3 }) {
  const H = `h${level}`
  return (
    <article className="card">
      <Link to={`/produkt/${p.slug}/`} className="card-link">
        <img src={asset(`img/${p.slug}.svg`)} alt="" width="200" height="200" loading="lazy" />
        <H>{p.name}</H>
      </Link>
      <p className="notes">{p.notes}</p>
      <p className="price">{euro(p.price)} <span className="unit">/ {p.weight}</span></p>
    </article>
  )
}
