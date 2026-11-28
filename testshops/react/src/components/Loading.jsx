export default function Loading({ what = 'Inhalt' }) {
  return <p className="loading" role="status">{what} wird geladen …</p>
}
