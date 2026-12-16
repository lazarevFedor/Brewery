import React, { useState, useEffect } from "react";
import {
  Link,
  Routes,
  Route,
  useSearchParams,
  useParams,
  Navigate,
  useLocation,
} from "react-router-dom";
import { Hop, I, Landscape } from "./art";
import { AddItem, Orders, Order } from "./orders";
import { Product } from "./products";
import { api, Btn, Load, Search, useApp, useData, money, Pairs } from "./ui";
import "./store.css";
import { Brewing } from "./brewing";

const picks = {
  "Все сорта": () => true,
  Фруктовые: (p) => ["Ягоды", "Фрукты", "Цитрус"].includes(p.aroma),
  "Мягкая горечь": (p) => p.ibu <= 20,
  "Для любителей хмеля": (p) => p.ibu >= 45,
  "Без алкоголя": (p) => p.abv === 0,
  "Собрать свой": (_, p) => p.kind === "template",
};
const names = { beer: "Всё пиво" };
const title = (c) => names[c.name] || c.name;
const contacts = {
  email: "contact@brewery.example",
  phone: "+7 (000) 123-45-67",
};
function trail(classes, id) {
  const path = [],
    seen = new Set();
  for (
    let c = classes.find((c) => c.id === id);
    c && c.parent && !seen.has(c.id);
    c = classes.find((v) => v.id === c.parent.id)
  ) {
    path.unshift(c);
    seen.add(c.id);
  }
  return path;
}
function Bottle({ product: p }) {
  const tone =
    {
      Ягоды: 0,
      Цитрус: 1,
      Шоколад: 2,
      Кофе: 2,
      Хвоя: 3,
      Фрукты: 4,
      Травы: 3,
      Солод: 5,
    }[p.parameters?.aroma] ?? p.id % 6;
  const [paper, ink, accent] = [
    ["#f1c4c2", "#823345", "#f7b49b"],
    ["#f4d692", "#a7491a", "#ffcc6f"],
    ["#c6b8b0", "#33292a", "#e7bb8a"],
    ["#c6dfcb", "#144c42", "#b7d795"],
    ["#f4c699", "#ab4a30", "#ffdf76"],
    ["#c6dfe6", "#22556b", "#eac987"],
  ][tone];
  return (
    <div
      className="bottle-scene"
      aria-hidden="true"
      style={{ "--paper": paper, "--ink": ink, "--accent": accent }}
    >
      <div className="seal">
        <Hop />
        <small>BREWERY</small>
      </div>
      <div className="bottle">
        <div className="label">
          <small>BREWERY</small>
          <svg viewBox="0 0 78 32" width="78" height="32">
            <circle cx={20 + 7 * tone} cy="15" r="12" fill={accent} />
            <path d="M0 29L19 12 30 20 47 9 78 30V32H0Z" fill="#ffeccc" />
            <path d="M0 25L18 20 34 26 63 15 78 22V32H0Z" fill={accent} />
            <path d="M0 22Q20 32 42 25T78 22V32H0Z" fill={ink} />
          </svg>
          <b>{p.name}</b>
        </div>
      </div>
    </div>
  );
}
function Tags({ p }) {
  const { abv, ibu, aroma } = p.parameters || {};
  return (
    <div className="flavours">
      {abv != null && <span>{abv}% алк.</span>}
      {ibu != null && <span>{ibu} IBU</span>}
      {aroma && <span>{aroma}</span>}
      {p.kind === "template" && <span>Свой рецепт</span>}
    </div>
  );
}
function Purchase({ product: p, drafts, choose }) {
  const [cart, select] = useState(String(drafts[0]?.id || ""));
  const { refresh } = useApp();
  const created = React.useRef(false);
  useEffect(
    () => () => {
      if (created.current) refresh();
    },
    [],
  );
  async function add(data) {
    let id = cart;
    if (!id) {
      id = String((await api("orders", "POST", {})).id);
      select(id);
      created.current = true;
    }
    const item = drafts
      .find((o) => String(o.id) === id)
      ?.items?.find((i) => i.product.id === p.id);
    if (item)
      await api("orders/" + id + "/items/" + item.id, "PATCH", {
        quantity: Math.round((item.quantity + data.quantity) * 1000) / 1000,
      });
    else await api("orders/" + id + "/items", "POST", data);
    created.current = false;
    choose(+id);
  }
  return (
    <>
      <p>{p.description}</p>
      <Tags p={p} />
      <h3>
        {p.kind === "template" ? "от " : ""}
        {money(p.price)} {p.amount ? " · " + p.amount + " " + p.units : ""}
      </h3>
      {!!drafts.length && (
        <label>
          Корзина
          <select value={cart} onChange={(e) => select(e.target.value)}>
            {drafts.map((o) => (
              <option key={o.id} value={o.id}>
                {o.number} · {money(o.total_price)}
              </option>
            ))}
            {cart && !drafts.some((o) => String(o.id) === cart) && (
              <option value={cart}>Новая корзина</option>
            )}
            <option value="">Создать другой черновик</option>
          </select>
        </label>
      )}
      <AddItem product={p} add={add} />
    </>
  );
}
function Shop({ buy, ready }) {
  const products = useData("products", true),
    classes = useData("classes");
  const [query, update] = useSearchParams();
  const cat = +query.get("category"),
    pick = query.get("pick") || "Все сорта";
  const [expanded, expand] = useState(false),
    [term, set] = useState(""),
    [sort, order] = useState(""),
    [min, low] = useState(""),
    [max, high] = useState("");
  function change(key, v) {
    const q = new URLSearchParams(query);
    if (v) q.set(key, v);
    else q.delete(key);
    update(q);
  }
  function reset() {
    update({});
    low("");
    high("");
    set("");
    order("");
  }
  const { open } = useApp();
  return (
    <>
      <div className="hero">
        <Landscape />
        <div className="intro">
          <div className="eyebrow">BREWERY · ПИВОВАРНЯ</div>
          <h1>Коллекция пива</h1>
          <p>Выберите сорт или соберите свой вариант.</p>
        </div>
      </div>
      <Load state={classes}>
        {(tree) => (
          <Load state={products}>
            {(rows) => {
              const all = rows.filter(
                (p) =>
                  !p.is_archived &&
                  p.is_final_product &&
                  ["simple", "template"].includes(p.kind),
              );
              const paths = new Map(
                all.map((p) => [p.id, trail(tree, p.class.id)]),
              );
              const counts = new Map();
              for (const path of paths.values())
                for (const c of path)
                  counts.set(c.id, (counts.get(c.id) || 0) + 1);
              const route = trail(tree, cat);
              const active = route.at(-1);
              const filtered = all.filter(
                (p) =>
                  (!cat || paths.get(p.id).some((c) => c.id === cat)) &&
                  (picks[pick] || picks["Все сорта"])(p.parameters || {}, p) &&
                  (min === "" || p.price >= +min) &&
                  (max === "" || p.price <= +max) &&
                  [
                    p.name,
                    p.description,
                    ...paths.get(p.id).map(title),
                    ...Object.values(p.parameters || {}),
                  ]
                    .join(" ")
                    .toLowerCase()
                    .includes(term.trim().toLowerCase()),
              );
              if (!sort) {
                const templates = filtered.filter((p) => p.kind === "template");
                const regular = filtered.filter((p) => p.kind === "simple");
                let t = 0,
                  r = 0;
                for (let i = 0; i < filtered.length; i++) {
                  filtered[i] =
                    t < templates.length &&
                    (i % 5 === 1 || r === regular.length)
                      ? templates[t++]
                      : regular[r++];
                }
              }
              if (sort)
                filtered.sort((a, b) =>
                  sort === "name"
                    ? a.name.localeCompare(b.name, "ru")
                    : (a.price - b.price) * (sort === "low" ? 1 : -1),
                );
              const branch = (parent) =>
                tree
                  .filter((c) => counts.has(c.id) && c.parent.id === parent)
                  .sort((a, b) => title(a).localeCompare(title(b), "ru"))
                  .map((c) => {
                    const onPath = route.some((x) => x.id === c.id);
                    const children = tree.some(
                      (x) => x.parent?.id === c.id && counts.has(x.id),
                    );
                    return (
                      <div key={c.id}>
                        <button
                          type="button"
                          className={cat === c.id ? "chosen" : ""}
                          onClick={() => change("category", c.id)}
                        >
                          {children && <I n="right" s={13} />} {title(c)}
                          <small>{counts.get(c.id)}</small>
                        </button>
                        {children && (c.name === "beer" || onPath) && (
                          <div className="nested">{branch(c.id)}</div>
                        )}
                      </div>
                    );
                  });
              return (
                <>
                  <div className="crumbs">
                    <button onClick={reset}>Каталог</button>
                    {route.map((c) => (
                      <React.Fragment key={c.id}>
                        <I n="right" s={14} />
                        <button onClick={() => change("category", c.id)}>
                          {title(c)}
                        </button>
                      </React.Fragment>
                    ))}
                  </div>
                  <div className="row shopbar">
                    <h2>
                      {active ? title(active) : "Все сорта"}{" "}
                      <small>{filtered.length}</small>
                    </h2>
                    <Search
                      value={term}
                      set={set}
                      placeholder="Сорт, стиль или вкус"
                    />
                    <select
                      aria-label="Сортировка"
                      onChange={(e) => order(e.target.value)}
                      value={sort}
                    >
                      <option value="">По умолчанию</option>
                      <option value="low">Сначала дешевле</option>
                      <option value="high">Сначала дороже</option>
                      <option value="name">По названию</option>
                    </select>
                  </div>
                  <div className="picks">
                    {Object.keys(picks).map((k) => (
                      <button
                        key={k}
                        aria-pressed={k === pick}
                        onClick={() => change("pick", k)}
                      >
                        {k}
                      </button>
                    ))}
                  </div>
                  <div className="shelf">
                    <section
                      className={"card filters " + (expanded ? "expanded" : "")}
                    >
                      <Btn
                        className="filter-toggle"
                        aria-expanded={expanded}
                        onClick={() => expand(!expanded)}
                        icon="range"
                      >
                        Категории и цена {expanded ? "−" : "+"}
                      </Btn>
                      <div className="row">
                        <b>Категории</b>
                        <button onClick={reset}>Сбросить</button>
                      </div>
                      <div className="branches">
                        {tree
                          .filter((c) => !c.parent)
                          .map((root) => (
                            <React.Fragment key={root.id}>
                              {branch(root.id)}
                            </React.Fragment>
                          ))}
                      </div>
                      <h3>Цена, ₽</h3>
                      <div className="price">
                        <input
                          type="number"
                          min="0"
                          aria-label="От"
                          placeholder="От"
                          value={min}
                          onChange={(e) => low(e.target.value)}
                        />
                        <input
                          type="number"
                          min="0"
                          aria-label="До"
                          placeholder="До"
                          value={max}
                          onChange={(e) => high(e.target.value)}
                        />
                      </div>
                    </section>
                    <div className="goods">
                      {!filtered.length && (
                        <div className="empty">
                          Подходящих сортов нет.
                          <Btn onClick={reset}>Сбросить фильтры</Btn>
                        </div>
                      )}
                      {filtered.map((p) => {
                        function info(expanded = false) {
                          open(
                            p.name,
                            <>
                              <Bottle product={p} />
                              <p>{p.description}</p>
                              <Tags p={p} />
                              <Brewing
                                key={p.id}
                                product={p}
                                expanded={expanded === true}
                              />
                              <div className="row purchase-row">
                                <Link to={"/products/" + p.id}>
                                  Состав и параметры →
                                </Link>
                                <Btn
                                  disabled={!ready}
                                  className="primary"
                                  onClick={() => buy(p)}
                                >
                                  {p.kind === "template"
                                    ? "Настроить"
                                    : "В корзину"}{" "}
                                  · {money(p.price)}
                                </Btn>
                              </div>
                            </>,
                          );
                        }
                        return (
                          <section className="card good" key={p.id}>
                            <button
                              className="photo"
                              onClick={() => info()}
                              aria-label={"Подробнее: " + p.name}
                            >
                              <Bottle product={p} />
                            </button>
                            <div className="good-info">
                              <small>
                                {title(p.class)}
                                {p.amount
                                  ? " · " + p.amount + " " + (p.units || "")
                                  : ""}
                              </small>
                              <button
                                className="good-title"
                                onClick={() => info()}
                              >
                                {p.name}
                              </button>
                              <Tags p={p} />
                              <p>{p.description}</p>
                              <button
                                type="button"
                                className="brew-link"
                                onClick={() => info(true)}
                              >
                                Посмотреть, как готовится{" "}
                                <span aria-hidden="true">↗</span>
                              </button>
                              <div className="row">
                                <strong>
                                  {p.kind === "template" ? "от " : ""}
                                  {money(p.price)}
                                </strong>
                                <Btn
                                  disabled={!ready}
                                  className="primary"
                                  onClick={() => buy(p)}
                                >
                                  {p.kind === "template"
                                    ? "Настроить"
                                    : "В корзину"}
                                </Btn>
                              </div>
                            </div>
                          </section>
                        );
                      })}
                    </div>
                  </div>
                </>
              );
            }}
          </Load>
        )}
      </Load>
    </>
  );
}
const pages = { about: "О нас", contacts: "Контакты", guide: "Как заказать" };
function Info({ page }) {
  return (
    <section className="card pad info">
      <Link to="/">← В каталог</Link>
      <h1>{pages[page]}</h1>
      {page === "about" && (
        <>
          <Landscape />
          <h2>От зерна до первого глотка</h2>
          <p>
            В Brewery мы собираем коллекцию сортов вокруг вкусов. Здесь
            соседствуют лёгкие лагеры, хвойные эли, шоколадные стауты и ягодные
            сауэры.
          </p>
          <p>
            Если хочется экспериментировать, откройте подборку «Собрать свой». В
            ней можно выбрать хмель, фруктовое пюре или обжарку солода. Перед
            добавлением в корзину мы проверяем, сочетаются ли выбранные
            параметры.
          </p>
          <Link to="/guide">Как оформить заказ →</Link>
        </>
      )}
      {page === "contacts" && (
        <>
          <h2>Связаться с пивоварней</h2>
          <p>Почта · {contacts.email}</p>
          <p>Телефон · {contacts.phone}</p>
          <p>Часы работы · ежедневно с 10:00 до 20:00</p>
          <small>
            Демонстрационные контакты. Для связи по заказу оставьте комментарий
            в черновике.
          </small>
        </>
      )}
      {page === "guide" && (
        <ol>
          {[
            [
              "Войдите или зарегистрируйтесь",
              "Просматривать витрину можно без регистрации. Чтобы сохранить корзину, укажите имя, логин и пароль.",
            ],
            [
              "Выберите пиво",
              "Укажите количество. Для настраиваемого сорта выберите обязательные параметры. Итоговая цена появится в корзине.",
            ],
            [
              "Проверьте черновик",
              "После добавления позиция сохраняется автоматически. Администратор сразу видит заявку, отправлять её отдельно не нужно. В разделе «Мои заказы» можно изменить количество, удалить позицию или оставить комментарий.",
            ],
            [
              "Дождитесь подтверждения",
              "Администратор подтверждает заказ и фиксирует итоговую сумму. Обновите заказ, чтобы увидеть статус. После подтверждения редактирование закрыто.",
            ],
          ].map(([a, b]) => (
            <li key={a}>
              <h3>{a}</h3>
              <p>{b}</p>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
function Item({ buy, ready }) {
  const { id } = useParams(),
    state = useData("products/" + id);
  return (
    <>
      <Load state={state}>
        {(p) =>
          !p.is_archived && p.is_final_product && p.kind !== "variant" ? (
            <div className="row card pad">
              <b>{money(p.price)}</b>
              <Btn className="primary" disabled={!ready} onClick={() => buy(p)}>
                {p.kind === "template" ? "Настроить" : "В корзину"}
              </Btn>
            </div>
          ) : null
        }
      </Load>
      <Product key={id} />
    </>
  );
}
export function Store({ logout }) {
  const { user, login, register, refresh, open } = useApp();
  const orders = useData(user ? "orders" : null, true);
  const location = useLocation();
  const key = "brewery.cart." + user?.customer_id;
  const [selected, select] = useState(() =>
    Number(sessionStorage.getItem(key)),
  );
  function choose(id) {
    select(id);
    sessionStorage.setItem(key, String(id));
  }
  const drafts = (orders.data || [])
    .filter((o) => !o.ordered_at)
    .sort(
      (a, b) =>
        Number(b.id === selected) - Number(a.id === selected) || b.id - a.id,
    );
  const count = (drafts[0]?.items || []).reduce(
    (sum, item) => sum + item.quantity,
    0,
  );
  const ready = !user || !!orders.data;
  function buy(p) {
    if (!user) {
      sessionStorage.setItem("brewery.pending", String(p.id));
      login();
      return;
    }
    open(p.name, <Purchase product={p} drafts={drafts} choose={choose} />);
  }
  useEffect(() => {
    if (!user || !ready) return;
    const id = sessionStorage.getItem("brewery.pending");
    if (!id) return;
    sessionStorage.removeItem("brewery.pending");
    api("products/" + id)
      .then(buy)
      .catch(() => {});
  }, [ready, user]);
  useEffect(() => {
    const id = Number(location.pathname.split("/orders/")[1]);
    if (id && drafts.some((o) => o.id === id) && selected !== id) choose(id);
  }, [location.pathname, orders.data]);
  const links = Object.entries(pages).map(([k, v]) => (
    <Link key={k} to={"/" + k}>
      {v}
    </Link>
  ));
  return (
    <div className="store">
      <header>
        <Link to="/" className="logo">
          <Hop />
          Brewery
        </Link>
        <Link to="/">Каталог</Link>
        <div className="page-links">{links}</div>
        <div className="spacer" />
        {user ? (
          <>
            <Link to="/orders">Мои заказы</Link>
            <Link
              className="btn basket"
              to={drafts.length ? "/orders/" + drafts[0].id : "/orders"}
            >
              <I n="orders" />
              Корзина <b aria-live="polite">{Number(count.toFixed(3))}</b>
            </Link>
            <Btn icon="login" title={user.username} onClick={logout}>
              Выйти
            </Btn>
          </>
        ) : (
          <>
            <Btn onClick={login}>Войти</Btn>
            <Btn className="gold" onClick={register}>
              Регистрация
            </Btn>
          </>
        )}
      </header>
      <article>
        {orders.error && (
          <p className="error">
            {orders.error}
            <Btn onClick={refresh}>Повторить</Btn>
          </p>
        )}
        <Routes>
          <Route path="/" element={<Shop buy={buy} ready={ready} />} />
          <Route
            path="/products/:id"
            element={<Item buy={buy} ready={ready} />}
          />
          {Object.keys(pages).map((k) => (
            <Route key={k} path={"/" + k} element={<Info page={k} />} />
          ))}
          {user && (
            <>
              <Route path="/orders" element={<Orders />} />
              <Route path="/orders/:id" element={<Order />} />
            </>
          )}
          <Route path="*" element={<Navigate replace to="/" />} />
        </Routes>
      </article>
      <footer className="foot">
        <div>
          <Link to="/" className="logo">
            <Hop />
            Brewery
          </Link>
          <small>© Brewery 2026 · 18+</small>
        </div>
        <div>
          <Link to="/">Каталог</Link>
          {links}
        </div>
        <div>
          <strong>Контакты</strong>
          <span>{contacts.phone}</span>
          <span>{contacts.email}</span>
          <small>Демонстрационные данные</small>
        </div>
      </footer>
    </div>
  );
}
