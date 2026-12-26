export async function api(path, body) {
  const res = await fetch(path, body === undefined ? {} : {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
  }).catch(() => { throw new Error('MediaHub ne répond pas. Vérifie que le conteneur tourne.') })
  const data = res.status === 204 ? null : await res.json().catch(() => null)
  if (!res.ok) throw Object.assign(new Error(data?.error ?? `Erreur ${res.status}`), { status: res.status })
  return data
}

export const count = (n, one, many) => `${n} ${n > 1 ? many : one}`

export function bytes(n) {
  const [v, u] = n >= 1e12 ? [n / 1e12, 'To'] : [n / 1e9, 'Go']
  return `${v.toLocaleString('fr-FR', { maximumFractionDigits: v < 10 ? 1 : 0 })} ${u}`
}

export const days = (iso, now) => Math.max(0, Math.floor((new Date(now) - new Date(iso)) / 864e5))

export function since(iso, now) {
  const h = Math.max(0, Math.floor((new Date(now) - new Date(iso)) / 36e5))
  return h < 1 ? "moins d'une heure" : h < 48 ? count(h, 'heure', 'heures') : count(Math.floor(h / 24), 'jour', 'jours')
}

export function day(iso, now) {
  const start = (d) => new Date(new Date(d).toDateString())
  const n = Math.round((start(now) - start(iso)) / 864e5)
  return n === 0 ? "Aujourd'hui" : n === 1 ? 'Hier'
    : new Date(iso).toLocaleDateString('fr-FR', { weekday: 'long', day: 'numeric' })
}

export const moment = (iso) => new Date(iso).toLocaleString('fr-FR', { weekday: 'short', hour: '2-digit', minute: '2-digit' })

// Découpe le Markdown simple des résumés en segments, sans jamais produire de HTML.
export const segments = (line) => line.split(/(?<!\\)\*\*/).map((t, i) => ({ bold: i % 2 === 1, text: t.replace(/\\(.)/g, '$1') }))

export const names = { radarr: 'Radarr', sonarr: 'Sonarr', seerr: 'Seerr', tautulli: 'Tautulli' }
