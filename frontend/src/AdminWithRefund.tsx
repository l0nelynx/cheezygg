import { useEffect, useState, type FormEvent } from "react"
import { RefreshCw, Save, ShieldCheck, SlidersHorizontal } from "lucide-react"
import { api, money, Order, statusLabel } from "./api"

function Button({ children, kind = "primary", ...props }: React.ButtonHTMLAttributes<HTMLButtonElement> & { kind?: "primary" | "ghost" | "danger" }) {
  return <button className={`button button-${kind}`} {...props}>{children}</button>
}

function Card({ children, className = "" }: { children: React.ReactNode; className?: string }) {
  return <section className={`card ${className}`}>{children}</section>
}

function Badge({ value }: { value: string }) {
  return <span className={`badge badge-${value}`}>{statusLabel(value)}</span>
}

type RefundCheck = {
  orderId: string
  supported: boolean
  totalDeductUsdt?: number
  penaltyNativeAmount?: number
  penaltyNativeCurrency?: string
  blockReason?: string
}

type PricingSettings = {
  markup_bps: number
  fixed_fee_kopecks: number
  updated_by?: number
  updated_at: string
}

export default function AdminWithRefund({ setError }: { setError: (v: string) => void }) {
  const [data, setData] = useState<any>(null)
  const [orders, setOrders] = useState<Order[]>([])
  const [pricing, setPricing] = useState<PricingSettings | null>(null)
  const [markupPercent, setMarkupPercent] = useState("")
  const [fixedFeeRub, setFixedFeeRub] = useState("")
  const [loading, setLoading] = useState(false)
  const [savingPricing, setSavingPricing] = useState(false)
  const [pricingSaved, setPricingSaved] = useState(false)
  const [check, setCheck] = useState<RefundCheck | null>(null)

  function applyPricing(value: PricingSettings) {
    setPricing(value)
    setMarkupPercent((value.markup_bps / 100).toFixed(2))
    setFixedFeeRub((value.fixed_fee_kopecks / 100).toFixed(2))
  }

  function load() {
    api<any>("/api/v1/admin/overview").then(setData).catch(e => setError(e.message))
    api<{ orders: Order[] }>("/api/v1/admin/orders").then(v => setOrders(v.orders)).catch(e => setError(e.message))
    api<PricingSettings>("/api/v1/admin/pricing").then(applyPricing).catch(e => setError(e.message))
  }

  useEffect(load, [])

  async function refresh() {
    setLoading(true)
    try {
      await api("/api/v1/admin/provider-snapshot/refresh", { method: "POST", body: "{}" })
      load()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }

  async function savePricing(event: FormEvent) {
    event.preventDefault()
    const markupBPS = Math.round(Number(markupPercent) * 100)
    const fixedFeeKopecks = Math.round(Number(fixedFeeRub) * 100)
    if (!Number.isFinite(markupBPS) || !Number.isFinite(fixedFeeKopecks)) {
      setError("Введите корректные значения комиссии")
      return
    }
    setSavingPricing(true)
    setPricingSaved(false)
    try {
      const value = await api<PricingSettings>("/api/v1/admin/pricing", {
        method: "PUT",
        body: JSON.stringify({ markup_bps: markupBPS, fixed_fee_kopecks: fixedFeeKopecks }),
      })
      applyPricing(value)
      setPricingSaved(true)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setSavingPricing(false)
    }
  }

  async function action(path: string) {
    try {
      await api(path, { method: "POST", body: "{}" })
      load()
    } catch (e) {
      setError((e as Error).message)
    }
  }

  async function checkRefund(orderId: string) {
    try {
      const value = await api<Omit<RefundCheck, "orderId">>(`/api/v1/admin/orders/${orderId}/refund/check`, { method: "POST", body: "{}" })
      setCheck({ ...value, orderId })
    } catch (e) {
      setError((e as Error).message)
    }
  }

  async function confirmRefund() {
    if (!check) return
    try {
      await api(`/api/v1/admin/orders/${check.orderId}/refund/confirm`, { method: "POST", body: "{}" })
      setCheck(null)
      load()
    } catch (e) {
      setError((e as Error).message)
    }
  }

  const previewMarkupBPS = Math.round(Number(markupPercent || 0) * 100)
  const previewFixedKopecks = Math.round(Number(fixedFeeRub || 0) * 100)
  const previewKopecks = Math.ceil(100000 * (10000 + previewMarkupBPS) / 10000) + previewFixedKopecks

  return <main className="shell admin-shell">
    <div className="page-heading">
      <div>
        <div className="eyebrow">OPERATOR CONSOLE</div>
        <h1>Состояние<br /><span className="accent">системы.</span></h1>
      </div>
      <Button kind="ghost" onClick={refresh} disabled={loading}>
        <RefreshCw size={16} className={loading ? "spin" : ""} /> Обновить GGP
      </Button>
    </div>

    <div className="metric-grid">
      <Card>
        <div className="metric-label">Баланс GGP</div>
        <strong className="metric-value">{data ? money(data.balance_kopecks || 0) : "—"}</strong>
        <span className="muted">Рабочий остаток</span>
      </Card>
      <Card>
        <div className="metric-label">Доступно по 90%</div>
        <strong className="metric-value accent">{data ? money(data.available_kopecks || 0) : "—"}</strong>
        <span className="muted">После активных резервов</span>
      </Card>
      <Card>
        <div className="metric-label">Курс / 1000 ₽</div>
        <strong className="metric-value">{data?.exchange_rate || "—"}</strong>
        <span className="muted">{data?.usd_price ? `${data.usd_price} USD` : "Нет snapshot"}</span>
      </Card>
    </div>

    <Card className="admin-settings">
      <div className="section-title">
        <div>
          <div className="section-kicker"><SlidersHorizontal size={15} /> PRICING</div>
          <h2>Комиссия сервиса</h2>
        </div>
        {pricing?.updated_at && <span className="muted">Обновлено {new Date(pricing.updated_at).toLocaleString("ru-RU")}</span>}
      </div>
      <form className="commission-form" onSubmit={savePricing}>
        <label>
          Комиссия, %
          <input type="number" min="0" max="100" step="0.01" required value={markupPercent} onChange={e => { setMarkupPercent(e.target.value); setPricingSaved(false) }} />
          <small>Добавляется к базовой сумме пополнения</small>
        </label>
        <label>
          Фиксированная часть, ₽
          <input type="number" min="0" max="10000" step="0.01" required value={fixedFeeRub} onChange={e => { setFixedFeeRub(e.target.value); setPricingSaved(false) }} />
          <small>Добавляется после процентной комиссии</small>
        </label>
        <div className="settings-preview">
          <span>Итого при пополнении на 1 000 ₽</span>
          <strong>{Number.isFinite(previewKopecks) ? money(previewKopecks) : "—"}</strong>
          <Button type="submit" disabled={savingPricing}>
            <Save size={15} /> {savingPricing ? "Сохраняем…" : "Сохранить комиссию"}
          </Button>
        </div>
      </form>
      <div className={`settings-note${pricingSaved ? " settings-note-success" : ""}`}>
        {pricingSaved ? "Настройки сохранены и уже применяются к новым расчётам." : "Изменение действует сразу для новых расчётов. Созданные ранее расчёты и заказы сохранят прежнюю цену."}
      </div>
    </Card>

    <Card className="admin-orders">
      <div className="section-title">
        <div><div className="eyebrow">ORDERS</div><h2>Заказы</h2></div>
        <span className="muted">{orders.length} записей</span>
      </div>
      <div className="table-head"><span>Заказ / Steam</span><span>Статусы</span><span>Сумма</span><span>Действия</span></div>
      {orders.map(order => <div className="table-row" key={order.id}>
        <span><strong>{order.id.slice(0, 8)}</strong><small>{order.steam_login}</small></span>
        <span><Badge value={order.payment_status} /> <Badge value={order.fulfillment_status} /></span>
        <strong>{money(order.payment_kopecks)}</strong>
        <span className="row-actions">
          {["waiting_funds", "manual_review", "failed"].includes(order.fulfillment_status) && <button onClick={() => action(`/api/v1/admin/orders/${order.id}/retry`)}>Retry</button>}
          <button onClick={() => action(`/api/v1/admin/orders/${order.id}/manual`)}>Review</button>
          {order.payment_status === "confirmed" && ["waiting_funds", "manual_review", "failed"].includes(order.fulfillment_status) && <button className="danger-link" onClick={() => checkRefund(order.id)}>Refund</button>}
        </span>
      </div>)}
    </Card>

    {check && <div className="modal-backdrop"><div className="modal card">
      <div className="section-kicker"><ShieldCheck size={16} /> PLATEGA CHECK</div>
      <h2>{check.supported ? "Возврат доступен" : "Возврат недоступен"}</h2>
      {check.supported ? <>
        <p className="muted">Platega разрешает отмену транзакции. Возможное списание: <strong>{check.totalDeductUsdt?.toFixed(6)} USDT</strong>{check.penaltyNativeAmount ? ` · ${check.penaltyNativeAmount} ${check.penaltyNativeCurrency || "RUB"}` : ""}.</p>
        <div className="modal-actions"><Button kind="ghost" onClick={() => setCheck(null)}>Нет</Button><Button kind="danger" onClick={confirmRefund}>Да, подтвердить возврат</Button></div>
      </> : <>
        <div className="alert alert-error">{check.blockReason || "Platega пока не разрешает возврат."}</div>
        <Button kind="ghost" onClick={() => setCheck(null)}>Закрыть</Button>
      </>}
    </div></div>}
  </main>
}
