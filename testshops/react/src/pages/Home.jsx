import { Link, useNavigate } from 'react-router-dom'
import { useProducts } from '../data.js'
import ProductCard from '../components/ProductCard.jsx'
import Loading from '../components/Loading.jsx'
import Title from '../components/Title.jsx'

export default function Home() {
  const products = useProducts()
  const navigate = useNavigate()
  const featured = products?.filter((p) => ['kolumbien-huila', 'espresso-nebelhorn', 'aethiopien-yirgacheffe'].includes(p.slug))

  return (
    <>
      <Title>Start</Title>
      <section className="hero">
        <h1>Frisch geröstet in den Alpen</h1>
        <p>Spezialitätenkaffee aus kleinen Chargen, jeden Dienstag frisch geröstet und in 2–3 Werktagen bei Ihnen.</p>
        <Link className="button primary" to="/kategorie/bohnen/">Zu den Kaffeebohnen</Link>
      </section>

      <section aria-labelledby="kat">
        <h2 id="kat">Kategorien</h2>
        <div className="tiles">
          <Link className="tile" to="/kategorie/bohnen/">Kaffeebohnen</Link>
          <Link className="tile" to="/kategorie/espresso/">Espresso</Link>
          {/* Crawler trap + A5: a div that navigates via a React onClick. React attaches the listener to the
              root, not to the div, and there is no href, so a link crawler never finds /kategorie/zubehoer/. */}
          <div className="tile" onClick={() => navigate('/kategorie/zubehoer/')}>Zubehör</div>
        </div>
      </section>

      <section aria-labelledby="beliebt">
        <h2 id="beliebt">Beliebt diese Woche</h2>
        {featured ? (
          <div className="grid">{featured.map((p) => <ProductCard key={p.slug} p={p} />)}</div>
        ) : <Loading what="Produkte" />}
      </section>
    </>
  )
}
