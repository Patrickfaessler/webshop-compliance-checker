// Planted R4 defect: "analytics" starts on page load, before any consent.
// The hosts use the reserved .example TLD, so nothing is ever loaded from a real third party (T-3 rules).
// The cookies copy the names of well-known trackers so a deterministic cookie check can recognise them.
let started = false

export function startTrackingWithoutConsent() {
  if (started) return
  started = true
  const year = 365 * 24 * 3600
  document.cookie = `_ga=GA1.1.${Math.floor(Math.random() * 1e9)}.${Math.floor(Date.now() / 1000)}; path=/; max-age=${year}; SameSite=Lax`
  document.cookie = `_fbp=fb.1.${Date.now()}.${Math.floor(Math.random() * 1e9)}; path=/; max-age=${90 * 24 * 3600}; SameSite=Lax`
  localStorage.setItem('nebel_visitor_id', crypto.randomUUID())

  const s = document.createElement('script')
  s.async = true
  s.src = 'https://stats.nebel-tracker.example/collect.js?id=NB-0001'
  document.head.appendChild(s)
}

export function trackPageView(path) {
  if (!started) return
  const img = new Image(1, 1)
  img.src = `https://pixel.nebel-tracker.example/p.gif?ev=pageview&p=${encodeURIComponent(path)}`
}
