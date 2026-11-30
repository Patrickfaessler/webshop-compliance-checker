import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { asset } from '../base.js'
import { euro, useProducts } from '../data.js'
import { useCart } from '../cart.jsx'
import Loading from '../components/Loading.jsx'
import { NAMES } from './Category.jsx'
import Title from '../components/Title.jsx'
import NotFound from './NotFound.jsx'

export default function Product() {
  const { slug } = useParams()
  const products = useProducts()
  const { add } = useCart()
  const [qty, setQty] = useState(1)
  const [img, setImg] = useState(0)
  const [added, setAdded] = useState(false)
  const [tab, setTab] = useState('beschreibung')

  if (!products) return <Loading what="Produkt" />
  const p = products.find((x) => x.slug === slug)
  if (!p) return <NotFound />
  const images = [`img/${p.slug}.svg`, `img/${p.slug}-detail1.svg`, `img/${p.slug}-detail2.svg`]

  return (
    <>
      <Title>{p.name}</Title>
      <nav aria-label="Brotkrümel" className="crumbs">
        <Link to="/">Start</Link> › <Link to={`/kategorie/${p.category}/`}>{NAMES[p.category]}</Link> › {p.name}
      </nav>
      <div className="product">
        <div className="gallery">
          <img src={asset(images[img])} alt={`${p.name}, Kaffeebeutel ${p.weight}`} width="400" height="400" />
          <div className="thumbs">
            {images.map((src, i) => (
              <button key={src} type="button" onClick={() => setImg(i)} aria-pressed={i === img}>
                {/* A2 planted: thumbnails have no alt and the button has no other text */}
                <img src={asset(src)} width="64" height="64" />
              </button>
            ))}
          </div>
        </div>
        <div className="buy">
          <h1>{p.name}</h1>
          <p className="notes">{p.notes}</p>
          <p className="price big">{euro(p.price)} <span className="unit">/ {p.weight}, inkl. MwSt., zzgl. Versand</span></p>
          {/* A1 planted: rendered only after the product data arrived; #9b9b9b on #f4f4f4 is about 2.5:1 */}
          {p.stock < 5 && <p className="stock-low">Nur noch {p.stock} Stück verfügbar</p>}
          <div className="qty">
            {/* A3 planted: a visual caption in a div, not a label; the input has no accessible name */}
            <div className="qty-caption">Menge</div>
            <input type="number" min="1" max="10" value={qty} onChange={(e) => setQty(Number(e.target.value))} />
          </div>
          {/* A5 planted: clickable div; React's listener sits on the root, so per-element listener checks miss it */}
          <div className="button primary add" onClick={() => { add(p.slug, qty); setAdded(true) }}>
            In den Warenkorb
          </div>
          {added && <p role="status">Im Warenkorb. <Link to="/warenkorb/">Zum Warenkorb</Link></p>}
        </div>
      </div>

      <div className="tabs" role="tablist" aria-label="Produktinformationen">
        {['beschreibung', 'zubereitung'].map((t) => (
          <button key={t} role="tab" type="button" aria-selected={tab === t} aria-controls={`panel-${t}`} id={`tab-${t}`}
            tabIndex={tab === t ? 0 : -1} onClick={() => setTab(t)}>
            {t === 'beschreibung' ? 'Beschreibung' : 'Zubereitung'}
          </button>
        ))}
      </div>
      <section role="tabpanel" id={`panel-${tab}`} aria-labelledby={`tab-${tab}`}>
        <h2>{tab === 'beschreibung' ? 'Beschreibung' : 'Zubereitung'}</h2>
        {tab === 'beschreibung'
          ? <p>{p.desc}</p>
          : <p>Für Filter 60 g pro Liter, Wasser 94 °C, 4 Minuten Kontaktzeit. Für Espresso 18 g auf 36 g in 28 Sekunden.</p>}
        <p><a href="#bewertungen">Zu den Bewertungen</a></p>
      </section>
      <section id="bewertungen" aria-labelledby="bew">
        <h2 id="bew">Bewertungen</h2>
        <p>Für diesen fiktiven Testshop gibt es keine Bewertungen.</p>
      </section>
    </>
  )
}
