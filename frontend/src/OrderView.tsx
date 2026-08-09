import { useEffect, useState } from "react"
import { ArrowLeft, ExternalLink, RefreshCw } from "lucide-react"
import { api, money, Order, statusLabel, usd } from "./api"

function orderHeading(order: Order) {
  if (order.payment_status === "pending") return ["Завершите", "оплату."]
  if (order.fulfillment_status === "completed") return ["Баланс Steam", "пополнен."]
  if (order.payment_status === "refund_pending") return ["Возврат", "оформляется."]
  if (order.payment_status === "refunded") return ["Деньги", "возвращены."]
  return ["Пополнение", "уже в работе."]
}
export default function OrderView({ id, back }: { id: string; back: () => void }) {
  const [order, setOrder] = useState<Order | null>(null)
  const [error, setError] = useState("")
  useEffect(() => { api<{ order: Order }>(`/api/v1/orders/${id}`).then(value => setOrder(value.order)).catch(caught => setError(caught.message)) }, [id])
  if (error) return <main className="auth-shell"><section className="card auth-card"><div className="alert alert-error">Не удалось открыть заказ. Обновите страницу или вернитесь в кабинет.</div><Button onClick={back}>Вернуться в кабинет</Button></section></main>
  if (!order) return <main className="auth-shell"><RefreshCw className="spin"/></main>
  const heading = orderHeading(order)
  return <main className="shell order-shell"><button className="text-action" onClick={back}><ArrowLeft size={16}/> Все заказы</button><div className="page-heading"><div><div className="eyebrow">[ ЗАКАЗ {order.id.slice(0, 8)} ]</div><h1>{heading[0]}<br/><span className="accent">{heading[1]}</span></h1></div><span className={`badge badge-${order.fulfillment_status}`}>{statusLabel(order.fulfillment_status)}</span></div><div className="order-detail-grid"><section className="card order-status-card"><div className="section-kicker">Текущий статус</div><h2>{statusLabel(order.fulfillment_status)}</h2><p className="muted">{order.payment_status === "pending" ? "Сумма и реквизиты уже готовы. После оплаты мы сразу начнём пополнение." : `Оплата: ${statusLabel(order.payment_status)}.`}</p>{order.payment_url && order.payment_status === "pending" && <a className="button" href={order.payment_url}>Оплатить заказ <ExternalLink size={16}/></a>}{order.payment_status === "confirmed" && order.fulfillment_status === "completed" && <div className="success-note">Готово — средства зачислены на аккаунт <strong>{order.steam_login}</strong>.</div>}</section><section className="card order-summary"><div><span>Steam-логин</span><strong>{order.steam_login}</strong></div><div><span>Получите на баланс</span><strong>{usd(order.credit_usd_cents)}</strong></div><div><span>Итого к оплате</span><strong>{money(order.payment_kopecks)}</strong></div></section></div></main>
}
function Button({ children, ...props }: React.ButtonHTMLAttributes<HTMLButtonElement>) { return <button className="button" {...props}>{children}</button> }
