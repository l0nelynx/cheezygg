import { useEffect, useState } from "react"
import { ArrowRight, ChevronDown, CircleHelp, LogIn, LogOut, UserRound, X } from "lucide-react"
import { api, User } from "./api"
import AdminWithRefund from "./AdminWithRefund"
import Account from "./Account"
import OrderView from "./OrderView"
import RechargeForm from "./RechargeForm"
import LegalPage from "./LegalPage"

export type Screen = "home" | "login" | "register" | "account" | "dashboard" | "order" | "admin" | "privacy" | "terms" | "refunds"

function Button({ children, kind = "primary", ...props }: React.ButtonHTMLAttributes<HTMLButtonElement> & { kind?: "primary" | "ghost" | "danger" }) {
  return <button className={`button button-${kind}`} {...props}>{children}</button>
}
function Card({ children, className = "" }: { children: React.ReactNode; className?: string }) {
  return <section className={`card ${className}`}>{children}</section>
}
function Header({ user, go, logout }: { user: User | null; go: (s: Screen, id?: string) => void; logout: () => void }) {
  return <header className="topbar">
    <button className="brand" onClick={() => go("home")}><img className="brand-logo" src="/logo.svg" alt="CheezyGG"/><span>Cheezy<span className="accent">GG</span></span></button>
    <nav>{user ? <><button className="nav-link" onClick={() => go("account")}>Кабинет</button>{user.admin && <button className="nav-link" onClick={() => go("admin")}>Операторская</button>}<button className="icon-link" onClick={logout} aria-label="Выйти"><LogOut size={16}/></button></> : <><button className="nav-link" onClick={() => go("login")}>Войти</button><button className="button button-small" onClick={() => go("register")}>Создать аккаунт</button></>}</nav>
  </header>
}
function FAQ() {
  const items = [
    { q: "Какой Steam-логин нужно указывать?", a: "Укажите имя аккаунта, которое используете для входа в Steam. Это не никнейм и не ссылка на профиль. Перед расчётом мы убедимся, что логин указан верно." },
    { q: "Сколько я получу на баланс?", a: "Точную сумму зачисления и итог к оплате вы увидите до перехода к оплате. Комиссия уже включена — дополнительных списаний со стороны CheezyGG не будет." },
    { q: "Как быстро придут деньги?", a: "Обычно пополнение начинается сразу после подтверждения оплаты и занимает несколько минут. Если потребуется больше времени, актуальный статус всегда будет виден в личном кабинете." },
    { q: "Почему зачисление указано в USD?", a: "Расчёт пополнения показывается в долларах. Steam отобразит полученные средства в валюте вашего аккаунта по своим правилам конвертации." },
    { q: "Нужна ли регистрация?", a: "Рассчитать стоимость можно без регистрации. Аккаунт понадобится для оплаты, сохранения Steam-логина, просмотра истории и быстрого повторения пополнений." },
    { q: "Можно ли отменить заказ и вернуть деньги?", a: "Если средства ещё не зачислены в Steam, мы проверим возможность возврата. После выполненного пополнения отменить перевод уже нельзя." },
  ]
  return <section id="faq" className="faq"><div className="section-kicker"><CircleHelp size={15}/> Полезная информация</div>{items.map(item => <details key={item.q}><summary>{item.q}<ChevronDown size={16}/></summary><p>{item.a}</p></details>)}</section>
}
function Home({ go, user, setError }: { go: (s: Screen, id?: string) => void; user: User | null; setError: (v: string) => void }) {
  return <main className="shell home-shell"><div className="home-intro"><div className="eyebrow">[ CHEEZYGG / STEAM ]</div><h1>Пополняйте Steam<br/><span className="accent">выгодно и быстро.</span></h1><p className="lead">Минимальная комиссия, удобная оплата в рублях и быстрое зачисление. Точную сумму вы увидите заранее — без скрытых доплат.</p></div><RechargeForm user={user} go={go} setError={setError}/><FAQ/></main>
}
function Auth({ mode, submit, go, error }: { mode: "login" | "register"; submit: (email: string, password: string) => void; go: (s: Screen, id?: string) => void; error: string }) {
  const [email, setEmail] = useState("")
  const [password, setPassword] = useState("")
  const login = mode === "login"
  return <main className="auth-shell"><Card className="auth-card"><div className="auth-icon">{login ? <LogIn/> : <UserRound/>}</div><div className="eyebrow">[ CHEEZYGG ACCOUNT ]</div><h1>{login ? "Рады видеть снова" : "Пополнять станет проще"}</h1><p className="muted">{login ? "Войдите, чтобы продолжить оплату, проверить заказы или быстро повторить пополнение." : "Сохраните Steam-логин, следите за заказами и получайте доступ к акциям и розыгрышам."}</p>{error && <div className="alert alert-error">{error}</div>}<form onSubmit={event => { event.preventDefault(); submit(email, password) }}><label>Email<input value={email} onChange={event => setEmail(event.target.value)} type="email" autoComplete="email" required /></label><label>Пароль<input value={password} onChange={event => setPassword(event.target.value)} type="password" minLength={8} required /></label><Button type="submit">{login ? "Войти в аккаунт" : "Создать аккаунт"}<ArrowRight size={16}/></Button></form><button className="text-action centered" onClick={() => go(login ? "register" : "login")}>{login ? "Нет аккаунта? Зарегистрироваться" : "Уже зарегистрированы? Войти"}</button></Card></main>
}
function App() {
  const path = window.location.pathname
  const [screen, setScreen] = useState<Screen>(path.startsWith("/privacy") ? "privacy" : path.startsWith("/terms") ? "terms" : path.startsWith("/refunds") ? "refunds" : path.startsWith("/admin") ? "admin" : path.startsWith("/account") || path.startsWith("/dashboard") ? "account" : path.startsWith("/orders/") ? "order" : path.startsWith("/login") ? "login" : path.startsWith("/register") ? "register" : "home")
  const [orderID, setOrderID] = useState(path.startsWith("/orders/") ? path.split("/")[2] : "")
  const [user, setUser] = useState<User | null>(null)
  const [error, setError] = useState("")
  useEffect(() => { api<{ user: User }>("/api/v1/me").then(value => setUser(value.user)).catch(() => undefined) }, [])
  const go = (next: Screen, id?: string) => { setError(""); setScreen(next); if (next === "order" && id) { setOrderID(id); history.pushState({}, "", `/orders/${id}`) } else history.pushState({}, "", next === "home" ? "/" : `/${next}`) }
  async function auth(email: string, password: string, mode: "login" | "register") { try { if (mode === "register") await api("/api/v1/auth/register", { method: "POST", body: JSON.stringify({ email, password }) }); const value = await api<{ user: User }>("/api/v1/auth/login", { method: "POST", body: JSON.stringify({ email, password }) }); setUser(value.user); go("account") } catch (caught) { setError((caught as Error).message) } }
  async function logout() { await api("/api/v1/auth/logout", { method: "POST", body: "{}" }).catch(() => undefined); setUser(null); go("home") }
  return <><Header user={user} go={go} logout={logout}/>{error && <div className="global-alert"><span>{error}</span><button onClick={() => setError("")}><X size={16}/></button></div>}{screen === "home" && <Home go={go} user={user} setError={setError}/>} {screen === "login" && <Auth mode="login" submit={(email, password) => auth(email, password, "login")} go={go} error={error}/>} {screen === "register" && <Auth mode="register" submit={(email, password) => auth(email, password, "register")} go={go} error={error}/>} {screen === "account" && user && <Account user={user} go={go} setError={setError}/>} {screen === "admin" && user?.admin && <AdminWithRefund setError={setError}/>} {screen === "order" && user && <OrderView id={orderID} back={() => go("account")}/>} {screen === "privacy" && <LegalPage kind="privacy"/>} {screen === "terms" && <LegalPage kind="terms"/>} {screen === "refunds" && <LegalPage kind="refunds"/>}<footer><span>© 2026 CheezyGG. All rights reserved.</span><nav className="footer-links"><a href="/privacy">Конфиденциальность</a><a href="/terms">Правила сервиса</a><a href="/refunds">Оплата и возвраты</a></nav><span>CheezyGG не связан с Valve Corporation или Steam.</span></footer></>
}

export default App
