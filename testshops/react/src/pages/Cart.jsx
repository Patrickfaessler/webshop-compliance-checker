import { Link } from 'react-router-dom'
import { useCart } from '../cart.jsx'
import { euro, useProducts } from '../data.js'
import Loading from '../components/Loading.jsx'
import Title from '../components/Title.jsx'

export default function Cart() {
  const { items, set } = useCart()
  const products = useProducts()
  const lines = products ? products.filter((p) => items[p.slug]).map((p) => ({ ...p, qty: items[p.slug] })) : null
  const total = lines?.reduce((s, l) => s + l.qty * l.price, 0) ?? 0

  return (
    <>
      <Title>Warenkorb</Title>
      <h1>Warenkorb</h1>
      {!lines ? <Loading what="Warenkorb" /> : lines.length === 0 ? (
        <p>Ihr Warenkorb ist leer. <Link to="/kategorie/bohnen/">Weiter einkaufen</Link></p>
      ) : (
        <table className="cart">
          <caption className="visually-hidden">Artikel im Warenkorb</caption>
          <thead><tr><th scope="col">Artikel</th><th scope="col">Menge</th><th scope="col">Summe</th></tr></thead>
          <tbody>
            {lines.map((l) => (
              <tr key={l.slug}>
                <td><Link to={`/produkt/${l.slug}/`}>{l.name}</Link></td>
                <td>
                  <label className="visually-hidden" htmlFor={`m-${l.slug}`}>Menge {l.name}</label>
                  <input id={`m-${l.slug}`} type="number" min="0" value={l.qty} onChange={(e) => set(l.slug, Number(e.target.value))} />
                </td>
                <td>{euro(l.qty * l.price)}</td>
              </tr>
            ))}
          </tbody>
          <tfoot><tr><th scope="row" colSpan={2}>Gesamt</th><td>{euro(total)}</td></tr></tfoot>
        </table>
      )}
      <p><Link className="button primary" to="/kasse/">Zur Kasse</Link></p>
    </>
  )
}
