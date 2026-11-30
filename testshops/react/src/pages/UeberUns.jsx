import { asset } from '../base.js'
import Title from '../components/Title.jsx'

export default function UeberUns() {
  return (
    <>
      <Title>Über uns</Title>
      <h1>Über uns</h1>
      <img className="deco" src={asset('img/kolumbien-huila-detail1.svg')} alt="" role="presentation" width="160" height="160" />
      <p>Seit 2019 rösten wir in einer alten Werkstatt am Fuß des Nebelhorns, zwei Mal pro Woche, in Chargen zu 12 kg.
        Unsere Rohkaffees kaufen wir direkt bei Kooperativen ein.</p>
      <h2>Unser Röster</h2>
      <p>Ein restaurierter Trommelröster aus dem Jahr 1968, mit Holzfeuer vorgeheizt.</p>
      {/* A4 trap: a hidden heading that skips levels; hidden headings are ignored (A4 logic 3) */}
      <div hidden><h5>Interne Notiz</h5></div>
    </>
  )
}
