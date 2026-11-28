import { useEffect, useState } from 'react'
import { asset } from './base.js'

// Content comes from JSON files after a short delay, like a shop API: nothing of it is in the HTML.
const DELAY_MS = 700
const cache = {}

function load(file) {
  cache[file] ??= fetch(asset(`data/${file}`))
    .then((r) => r.json())
    .then((d) => new Promise((ok) => setTimeout(() => ok(d), DELAY_MS)))
  return cache[file]
}

export function useJson(file) {
  const [data, setData] = useState(null)
  useEffect(() => {
    let live = true
    load(file).then((d) => live && setData(d))
    return () => { live = false }
  }, [file])
  return data
}

export const useProducts = () => useJson('products.json')
export const euro = (n) => n.toLocaleString('de-AT', { style: 'currency', currency: 'EUR' })
