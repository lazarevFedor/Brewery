import React, { useState, useEffect } from "react";
import { createRoot } from "react-dom/client";
import {
  HashRouter,
  Routes,
  Route,
  NavLink,
  Link,
  useLocation,
} from "react-router-dom";
import { I, Hop, Landscape } from "./art";
import {
  AppContext,
  api,
  Btn,
  Dialog,
  Fields,
  Submit,
  useApp,
  useData,
  Load,
} from "./ui";
import { Orders, Order, OrderRows, NewOrder } from "./orders";
import { Catalog, Product } from "./products";
import { Directory, Formula } from "./directory";
import "./style.css";
import { Store } from "./store";

const groups = [
  ["Рабочее место", { home: "Обзор", orders: "Заказы", customers: "Клиенты" }],
  [
    "Производство",
    { products: "Изделия", operations: "Операции", equipment: "Оборудование" },
  ],
  [
    "Справочники",
    {
      classes: "Классы",
      range: "Параметры",
      aggregates: "Агрегаты",
      fn: "Функции и правила",
    },
  ],
];
const names = Object.assign({}, ...groups.map((g) => g[1]));
function Welcome() {
  const { login, register } = useApp();
  return (
    <section className="card pad">
      <h2>Мои заказы</h2>
      <p>
        Войдите, чтобы собрать заказ и передать его на подтверждение
        администратору.
      </p>
      <div className="tools">
        <Btn className="primary" onClick={login}>
          Войти
        </Btn>
        <Btn onClick={register}>Зарегистрироваться</Btn>
      </div>
    </section>
  );
}
function Dashboard() {
  const { open, admin, user, login } = useApp();
  const classes = useData(user ? null : "classes");
  const orders = useData(user ? "orders" : null, true),
    products = useData("products", true),
    customers = useData(admin ? "customers" : null, true);
  return (
    <>
      <div className="hero">
        <Landscape />
        <div className="intro">
          <div className="eyebrow">ПАНЕЛЬ УПРАВЛЕНИЯ</div>
          <h1>Моя пивоварня</h1>
          <div className="tools">
            <Btn
              className="primary"
              icon="plus"
              onClick={user ? () => open("Новый заказ", <NewOrder />) : login}
            >
              Новый заказ
            </Btn>
            <Link className="btn" to="/products">
              К каталогу <I n="arrow" s={17} />
            </Link>
          </div>
        </div>
      </div>
      <div className="stats">
        {[
          user
            ? ["orders", orders, admin ? "Всего заказов" : "Мои заказы"]
            : ["classes", classes, "Классов"],
          ["products", products, "Изделий в каталоге"],
          admin
            ? ["customers", customers, "Клиентов"]
            : [
                "products?kind=template",
                { data: products.data?.filter((p) => p.kind === "template") },
                "Шаблонов",
              ],
        ].map(([k, s, v]) => (
          <Link className={"card stat " + k} to={"/" + k} key={k}>
            <span className="tile">
              <I n={k.split("?")[0]} s={25} />
            </span>
            <div>
              {v}
              <strong>{s.data?.length ?? "—"}</strong>
            </div>
            <I n="right" s={17} />
          </Link>
        ))}
      </div>
      <div className="dashboard">
        {!user ? (
          <Welcome />
        ) : (
          <section className="card">
            <div className="row pad">
              <h2>Последние заказы</h2>
              <Link to="/orders">
                Все заказы <I n="arrow" s={16} />
              </Link>
            </div>
            <Load state={orders}>
              {(rows) => (
                <OrderRows
                  compact
                  rows={[...rows].sort((a, b) => b.id - a.id).slice(0, 6)}
                />
              )}
            </Load>
          </section>
        )}
        <section className="card shortcuts">
          <h2>Быстрый доступ</h2>
          {[
            ["products?kind=template", "products", "Шаблоны изделий"],
            ["operations", "operations", "Техоперации"],
            ["equipment", "equipment", "Оборудование"],
            ["classes", "classes", "Дерево классов"],
          ].map(([url, icon, name]) => (
            <Link key={url} to={"/" + url}>
              <I n={icon} />
              {name}
              <I n="right" s={16} />
            </Link>
          ))}
        </section>
      </div>
    </>
  );
}
function App() {
  const [user, setUser] = useState(null);
  const [pending, waiting] = useState(!!sessionStorage.getItem("brewery"));
  const admin = user?.role === "admin";
  const hidden = (k) =>
    !admin && ["range", "aggregates", "fn", "customers"].includes(k);
  const [rev, setRev] = useState(0),
    [modal, setModal] = useState(null),
    [menu, toggle] = useState(false),
    [notice, tell] = useState("");
  const location = useLocation(),
    key = location.pathname.split("/")[1] || "home";
  const refresh = () => setRev((r) => r + 1);
  function close() {
    setModal(null);
  }
  function open(title, body) {
    setModal({ title, body });
  }
  function done() {
    close();
    refresh();
    tell("Готово");
  }
  function logout() {
    sessionStorage.removeItem("brewery");
    setUser(null);
    close();
    refresh();
  }
  function login(register = false) {
    open(
      register ? "Регистрация" : "Вход в Brewery",
      <Submit
        key={String(register)}
        label={register ? "Зарегистрироваться" : "Войти"}
        save={async (fd) => {
          const { name, username, password } = Object.fromEntries(fd);
          if (register)
            await api("register", "POST", { name, username, password });
          const { token, ...user } = await api("login", "POST", {
            username,
            password,
          });
          if (!token || !user.role)
            throw Error("Обновите сервер Brewery для входа");
          sessionStorage.setItem("brewery", token);
          setUser(user);
        }}
      >
        <Fields
          fields={[
            register && ["name", "Имя или организация", "text", "", true],
            [
              "username",
              "Логин",
              "text",
              "",
              true,
              { autoComplete: "username" },
            ],
            [
              "password",
              register ? "Пароль от 8 символов" : "Пароль",
              "password",
              "",
              true,
              {
                autoComplete: register ? "new-password" : "current-password",
                minLength: register ? 8 : 1,
              },
            ],
          ]}
        />
        <Btn onClick={() => login(!register)}>
          {register ? "Уже есть аккаунт" : "Создать аккаунт"}
        </Btn>
      </Submit>,
    );
  }
  useEffect(() => {
    const token = sessionStorage.getItem("brewery");
    if (!token) return;
    api("me")
      .then((u) => {
        if (sessionStorage.getItem("brewery") === token) setUser(u);
      })
      .catch(() => {
        if (sessionStorage.getItem("brewery") === token) logout();
      })
      .finally(() => waiting(false));
  }, []);
  useEffect(() => {
    toggle(false);
    close();
    window.scrollTo(0, 0);
  }, [location.pathname]);
  useEffect(() => {
    if (notice) {
      const t = setTimeout(() => tell(""), 3200);
      return () => clearTimeout(t);
    }
  }, [notice]);
  useEffect(() => {
    function expired() {
      logout();
      tell("Сессия истекла. Войдите снова.");
    }
    window.addEventListener("expired", expired);
    return () => window.removeEventListener("expired", expired);
  }, []);
  if (pending) return <div className="empty">Загрузка…</div>;
  return (
    <AppContext.Provider
      value={{
        admin,
        user,
        login: () => login(),
        register: () => login(true),
        rev,
        refresh,
        open,
        close,
        done,
      }}
    >
      {!admin ? (
        <Store key={user?.username || ""} logout={logout} />
      ) : (
        <>
          {" "}
          {menu && <div className="scrim" onClick={() => toggle(false)} />}
          <aside className={menu ? "visible" : ""}>
            <Link to="/" className="logo">
              <Hop />
              Brewery
            </Link>
            {groups.map(([title, links]) => (
              <nav key={title}>
                <small>{title}</small>
                {Object.entries(links)
                  .filter(([k]) => !hidden(k))
                  .map(([k, n]) => (
                    <NavLink key={k} to={k === "home" ? "/" : "/" + k}>
                      <I n={k} />
                      {k === "orders" && !admin ? "Мои заказы" : n}
                    </NavLink>
                  ))}
              </nav>
            ))}
            <div className="account">
              <b>{user?.username[0]?.toUpperCase() || "Г"}</b>
              <div>
                {user?.username || "Гость"}
                <small>
                  {admin
                    ? "Администратор"
                    : user
                      ? "Пользователь"
                      : "Без авторизации"}
                </small>
              </div>
            </div>
          </aside>
          <main>
            <header>
              <Btn
                className="burger"
                icon="menu"
                aria-label="Меню"
                onClick={() => toggle(true)}
              />
              <span className="crumb">
                Пивоварня <I n="right" s={15} />
              </span>
              <b>{names[key]}</b>
              <div className="spacer" />
              <span className="today">
                <I n="date" s={17} />
                {new Date().toLocaleDateString("ru-RU", {
                  day: "numeric",
                  month: "long",
                  year: "numeric",
                })}
              </span>
              <Btn
                icon="refresh"
                title="Обновить"
                aria-label="Обновить"
                onClick={refresh}
              />
              <Btn icon="login" onClick={user ? logout : () => login()}>
                {user ? "Выйти" : "Войти"}
              </Btn>
            </header>
            <article key={user?.username || ""}>
              {hidden(key) ? (
                <Link to="/">К обзору</Link>
              ) : key === "orders" && !user ? (
                <Welcome />
              ) : (
                <Routes>
                  <Route path="/" element={<Dashboard />} />
                  <Route path="/products" element={<Catalog />} />
                  <Route
                    path="/products/:id"
                    element={<Product key={location.pathname} />}
                  />
                  <Route path="/orders" element={<Orders />} />
                  <Route
                    path="/orders/:id"
                    element={<Order key={location.pathname} />}
                  />
                  <Route path="/fn" element={<Formula />} />
                  {[
                    "customers",
                    "classes",
                    "equipment",
                    "operations",
                    "range",
                    "aggregates",
                  ].map((k) => (
                    <Route
                      key={k}
                      path={"/" + k}
                      element={<Directory key={k} page={k} title={names[k]} />}
                    />
                  ))}
                  <Route path="*" element={<Link to="/">К обзору</Link>} />
                </Routes>
              )}
            </article>
          </main>
        </>
      )}
      {modal && <Dialog title={modal.title}>{modal.body}</Dialog>}
      {notice && (
        <div className="toast" role="status">
          {notice}
        </div>
      )}
    </AppContext.Provider>
  );
}
createRoot(document.getElementById("root")).render(
  <HashRouter future={{ v7_startTransition: true, v7_relativeSplatPath: true }}>
    <App />
  </HashRouter>,
);
