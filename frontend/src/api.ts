export type User = { id: number; email: string; admin?: boolean }
export type Order = {
  id: string
  steam_login: string
  base_kopecks: number
  provider_cost_kopecks: number
  credit_usd_cents: number
  payment_kopecks: number
  payment_status: string
  fulfillment_status: string
  payment_url?: string
  created_at?: string
}
export type Quote = {
  id: string
  steam_login: string
  base_kopecks: number
  provider_cost_kopecks: number
  credit_usd_cents: number
  payment_kopecks: number
  expires_at: string
}

let csrf = ""
export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const method = (init.method || "GET").toUpperCase()
  const headers = new Headers(init.headers)
  headers.set("Accept", "application/json")
  if (method !== "GET") {
    headers.set("Content-Type", "application/json")
    if (!csrf) {
      const token = await fetch("/api/v1/csrf", { credentials: "same-origin" })
      if (token.ok) csrf = (await token.json()).csrf
    }
    if (csrf) headers.set("X-CSRF-Token", csrf)
  }
  const response = await fetch(path, { ...init, headers, credentials: "same-origin" })
  const payload = await response.json().catch(() => ({}))
  if (!response.ok) throw new Error(payload.message || payload.error || "Не удалось выполнить запрос")
  return payload as T
}

export const money = (kopecks: number) => `${(kopecks / 100).toLocaleString("ru-RU", { minimumFractionDigits: 2 })} ₽`
export const usd = (cents: number) => `$${(cents / 100).toLocaleString("en-US", { minimumFractionDigits: 2 })}`

export function statusLabel(value: string) {
  const labels: Record<string, string> = {
    pending: "Ожидает оплаты", confirmed: "Оплачено", canceled: "Оплата отменена",
    refund_pending: "Оформляем возврат", refunded: "Деньги возвращены", chargebacked: "Платёж оспорен",
    not_started: "Готовим заказ", queued: "Готовим пополнение", processing: "Зачисляем средства",
    waiting_funds: "Пополнение немного задерживается", manual_review: "Проверяем заказ",
    completed: "Средства зачислены", failed: "Нужна помощь с заказом",
  }
  return labels[value] || value
}
