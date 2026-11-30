import { useEffect, useState } from 'react'
import { asset } from './base.js'

// Content comes from JSON files after a short delay, like a shop API: nothing of it is in the HTML.
const DELAY_MS = 700
const cache = {}

function load(file) {
  cache[file] ??= fetch(asset(`data/${file}`))
    .then((r) => {
      if (!r.ok) throw new Error(`${file}: HTTP ${r.status}`)
      return r.json()
    })
    .then((d) => new Promise((ok) => setTimeout(() => ok(d), DELAY_MS)))
    .catch((e) => {
      delete cache[file] // the next page visit tries again instead of reusing the failure
      throw e
    })
  return cache[file]
}

// useJson returns null while the file loads. A failed load is thrown during render, so the LoadError boundary
// (App.jsx) shows an error instead of a loading message that never ends.
export function useJson(file) {
  const [data, setData] = useState(null)
  const [error, setError] = useState(null)
  useEffect(() => {
    let live = true
    load(file).then((d) => live && setData(d), (e) => live && setError(e))
    return () => { live = false }
  }, [file])
  if (error) throw error
  return data
}

export const useProducts = () => useJson('products.json')
export const euro = (n) => n.toLocaleString('de-AT', { style: 'currency', currency: 'EUR' })
