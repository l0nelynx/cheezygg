import { useEffect, useState } from "react"
import { ArrowRight, Check, Gamepad2, ShieldCheck } from "lucide-react"
import { api, money, Quote, User, usd } from "./api"

type Props = { user: User | null; go: (screen: any, id?: string) => void; setError: (value: string) => void }

export default function RechargeForm({ user, go, setError }: Props) {
  const [login, setLogin] = useState("")
  const [amount, setAmount] = useState("1000")
  const [quote, setQuote] = useState<Quote | null>(null)
  const [save, setSave] = useState(false)
  const [busy, setBusy] = useState(false)
  const [savePrompt, setSavePrompt] = useState(false)

  useEffect(() => { if (user) api<{ steam_login: string }>("/api/v1/profile/steam-account").then(v => setLogin(v.steam_login || "")).catch(() => undefined) }, [user])

  async function calculate() {
    setBusy(true)
    try {
      if (save && !user) { setSavePrompt(true); setBusy(false); return }
      if (save && user) await api("/api/v1/profile/steam-account", { method: "PUT", body: JSON.stringify({ steam_login: login }) })
      const v = await api<{ quote: Quote }>("/api/v1/quotes", { method: "POST", body: JSON.stringify({ steam_login: login, amount: Number(amount.replace(",", ".")) }) })
      setQuote(v.quote); setError("")
    } catch (e) { setError((e as Error).message) } finally { setBusy(false) }
  }
  async function checkout() {
    if (!quote) return
    if (!user) { go("login"); return }
    setBusy(true)
    try { const v = await api<{ order: any }>("/api/v1/orders", { method: "POST", body: JSON.stringify({ quote_id: quote.id }) }); go("order", v.order.id) }
    catch (e) { setError((e as Error).message) } finally { setBusy(false) }
  }
  return <>
    <section className="recharge-layout">
      <div className="card calculator recharge-card">
        <div className="section-kicker"><Gamepad2 size={16}/> Рассчитать пополнение</div>
        <h2>Сколько хотите зачислить?</h2>
        <p className="muted">Укажите Steam-логин и сумму. До оплаты покажем размер зачисления и полную стоимость с комиссией.</p>
        <label>Steam-логин<input value={login} onChange={e => setLogin(e.target.value)} placeholder="Например, cheezy_player" autoComplete="off" /></label>
        <label>Сумма пополнения, ₽<input value={amount} onChange={e => setAmount(e.target.value)} inputMode="decimal" /></label>
        <div className="quick-amounts">{[350, 1000, 2500, 5000].map(v => <button key={v} onClick={() => setAmount(String(v))}>{v.toLocaleString("ru-RU")} ₽</button>)}</div>
        <label className="check-row"><input type="checkbox" checked={save} onChange={e => { if (e.target.checked && !user) setSavePrompt(true); else setSave(e.target.checked) }} /><span>Запомнить логин для следующего пополнения</span></label>
        {quote ? <div className="quote-result"><div><span>Зачислится в Steam</span><strong>{usd(quote.credit_usd_cents)}</strong></div><div><span>К оплате</span><strong>{money(quote.payment_kopecks)}</strong></div><button className="button" onClick={checkout} disabled={busy}>{user ? "Перейти к оплате" : "Войти для оплаты"}<ArrowRight size={16}/></button><button className="text-action" onClick={() => setQuote(null)}>Изменить сумму</button></div> : <button className="button" onClick={calculate} disabled={busy || !login || !amount}>Рассчитать стоимость <ArrowRight size={16}/></button>}
      </div>
      <aside className="card benefits-card"><div className="section-kicker"><ShieldCheck size={16}/> Преимущества CheezyGG</div><h3>Выгодно и удобно</h3><ul><li>Минимальная комиссия без скрытых доплат</li><li>Быстрое зачисление после оплаты</li><li>Удобная оплата в рублях</li></ul>{!user && <><p className="muted">Создайте аккаунт, чтобы сохранить логин, видеть историю и участвовать в акциях.</p><button className="button button-ghost" onClick={() => go("register")}>Создать аккаунт</button></>}</aside>
    </section>
    {savePrompt && <div className="modal-backdrop" onClick={() => setSavePrompt(false)}><div className="modal-card" onClick={e => e.stopPropagation()}><h3>Сохраните логин в аккаунте</h3><p className="muted">Зарегистрируйтесь один раз — Steam-логин будет автоматически подставляться при следующих пополнениях. В аккаунте также сохраняется история заказов.</p><div className="modal-actions"><button className="button button-ghost" onClick={() => setSavePrompt(false)}>Продолжить без сохранения</button><button className="button" onClick={() => go("register")}>Создать аккаунт</button></div></div></div>}
  </>
}
