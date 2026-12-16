import { parameterLabel, parameterPairs, unitLabel } from "./parameter-labels";
import React, { useState } from "react";
import {
  Link,
  useParams,
  useNavigate,
  useSearchParams,
} from "react-router-dom";
import {
  api,
  Btn,
  Fields,
  Submit,
  useApp,
  useData,
  Load,
  Heading,
  Table,
  money,
  date,
  Search,
  options,
  read,
  Actions,
  useActions,
  kinds,
  Pairs,
} from "./ui";
const quantity = (v) => [
  "quantity",
  "Количество",
  "number",
  v,
  true,
  { min: 0.001, max: 9999999.999, step: 0.001 },
];
export function NewOrder({ order }) {
  const { admin } = useApp();
  const customers = useData(admin ? "customers" : null, true);
  const go = useNavigate();
  return (
    <Load state={admin ? customers : { data: [] }}>
      {(rows) => {
        if (admin && !rows.length)
          return (
            <p>
              Сначала <Link to="/customers">добавьте клиента</Link>.
            </p>
          );
        const fields = [
          admin && [
            "customer_id",
            "Клиент",
            options(rows),
            order?.customer.id,
            true,
          ],
          order && ["number", "Номер заказа", "text", order.number, true],
          ["comment", "Комментарий", "memo", order?.comment],
        ];
        return (
          <Submit
            label={order ? "Сохранить" : "Создать заказ"}
            save={async (fd) => {
              const saved = await api(
                order ? "orders/" + order.id : "orders",
                order ? "PATCH" : "POST",
                read(fd, fields, !!order),
              );
              if (!order) go("/orders/" + saved.id);
            }}
          >
            <Fields fields={fields} />
          </Submit>
        );
      }}
    </Load>
  );
}
function Status({ order }) {
  return (
    <span className={"badge " + (order.ordered_at ? "" : "amber")}>
      {order.ordered_at ? "Подтверждён" : "Черновик"}
    </span>
  );
}
export function OrderRows({ rows, compact }) {
  return (
    <Table
      heads={[
        "Заказ",
        "Клиент",
        ...(compact ? [] : ["Создан"]),
        "Состояние",
        "Сумма",
      ]}
      rows={rows.map((o) => [
        <Link to={"/orders/" + o.id}>{o.number}</Link>,
        o.customer.name,
        ...(compact ? [] : [date(o.created_at)]),
        <Status order={o} />,
        money(o.total_price),
      ])}
      empty="Заказов пока нет"
    />
  );
}
export function Orders() {
  const { open, admin, refresh } = useApp(),
    [query, setQuery] = useSearchParams(),
    customers = useData(admin ? "customers" : null, true),
    state = useData(
      "orders" +
        (admin && query.get("customer_id")
          ? "?customer_id=" + query.get("customer_id")
          : ""),
      true,
    );
  const [term, set] = useState(""),
    [status, filter] = useState("");
  return (
    <>
      <Heading title={admin ? "Заказы" : "Мои заказы"}>
        <Btn icon="refresh" title="Обновить заказы" onClick={refresh} />
        <Btn
          className="primary"
          icon="plus"
          onClick={() => open("Новый заказ", <NewOrder />)}
        >
          Новый заказ
        </Btn>
      </Heading>
      <section className="card">
        <div className="tools pad">
          <Search value={term} set={set} placeholder="Номер или клиент" />
          {admin && (
            <select
              aria-label="Заказчик"
              value={query.get("customer_id") || ""}
              onChange={(e) =>
                setQuery(e.target.value ? { customer_id: e.target.value } : {})
              }
            >
              <option value="">Все заказчики</option>
              {customers.data?.map((c) => (
                <option value={c.id} key={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          )}
          <select
            aria-label="Состояние заказа"
            onChange={(e) => filter(e.target.value)}
          >
            <option value="">Все заказы</option>
            <option value="draft">Черновики</option>
            <option value="placed">Подтверждённые</option>
          </select>
        </div>
        <Load state={state}>
          {(rows) => (
            <OrderRows
              rows={rows
                .filter(
                  (o) =>
                    (!status || !!o.ordered_at === (status === "placed")) &&
                    (o.number + " " + o.customer.name)
                      .toLowerCase()
                      .includes(term.toLowerCase()),
                )
                .sort((a, b) => b.id - a.id)}
            />
          )}
        </Load>
      </section>
    </>
  );
}
export function AddItem({ path, product, add }) {
  const products = useData(product ? null : "products", true),
    [id, set] = useState(product?.id || 0);
  const [quote, updateQuote] = useState(null);
  const selected = product || products.data?.find((x) => x.id === id);
  const template = selected?.kind === "template";
  const config = useData(template ? "products/" + id + "/config" : null);
  return (
    <Load state={product ? { data: [product] } : products}>
      {(rows) => {
        const available = rows.filter(
          (p) =>
            !p.is_archived &&
            p.is_final_product &&
            ["simple", "template"].includes(p.kind),
        );
        if (!available.length)
          return <p>В каталоге пока нет готовой продукции.</p>;
        return (
          <>
            {!product && (
              <label>
                Готовая продукция
                <select value={id} onChange={(e) => set(+e.target.value)}>
                  <option value="0">Выберите изделие…</option>
                  {available.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name} · {kinds[p.kind]} #{p.id} · {money(p.price)}
                    </option>
                  ))}
                </select>
              </label>
            )}
            {selected && (
              <Load key={id} state={template ? config : { data: {} }}>
                {(c) => {
                  const ranges = c.range_parameters || [],
                    enums = c.enum_parameters || [];
                  const fields = ranges.map(({ parameter: p, required }, i) => [
                    "r" + i,
                    parameterLabel(p.field_name) +
                      " (" +
                      p.min_val +
                      "…" +
                      p.max_val +
                      " " +
                      unitLabel(p.unit) +
                      ") · " +
                      money(p.price_per_unit) +
                      "/ед.",
                    "number",
                    "",
                    required,
                    { min: p.min_val, max: p.max_val, step: 0.001 },
                  ]);
                  enums.forEach(({ parameter: p, required, values }, i) =>
                    fields.push([
                      "e" + i,
                      parameterLabel(p.field_name),
                      values.map((v, n) => [
                        n,
                        String(v.value) + " · +" + money(v.price),
                      ]),
                      "",
                      required,
                    ]),
                  );
                  return (
                    <Submit
                      label={add ? "В корзину" : "Добавить в заказ"}
                      save={(fd) => {
                        const params = Object.fromEntries([
                          ...ranges.flatMap(({ parameter: p }, i) =>
                            fd.get("r" + i) === ""
                              ? []
                              : [[p.field_name, +fd.get("r" + i)]],
                          ),
                          ...enums.flatMap(({ parameter: p, values }, i) =>
                            fd.get("e" + i) === ""
                              ? []
                              : [
                                  [
                                    p.field_name,
                                    values[+fd.get("e" + i)].value,
                                  ],
                                ],
                          ),
                        ]);
                        const send = add || ((data) => api(path, "POST", data));
                        return send({
                          product_id: id,
                          quantity: +fd.get("quantity"),
                          ...(template && { parameters: params }),
                        });
                      }}
                    >
                      {template && (
                        <>
                          <h3>Настройка варианта</h3>
                          <Pairs data={parameterPairs(c.fixed_parameters)} />
                          {c.constraints?.map((x) => (
                            <p key={x.code}>{x.message}</p>
                          ))}
                        </>
                      )}
                      <div
                        onChange={(e) => {
                          const data = new FormData(e.target.form);
                          const extras =
                            ranges.reduce(
                              (a, r, i) =>
                                a +
                                Number(data.get("r" + i)) *
                                  (r.parameter.price_per_unit || 0),
                              0,
                            ) +
                            enums.reduce((a, r, i) => {
                              const index = data.get("e" + i);
                              return (
                                a +
                                (index === ""
                                  ? 0
                                  : r.values[+index]?.price || 0)
                              );
                            }, 0);
                          updateQuote({
                            id,
                            total:
                              (Math.round((selected.price + extras) * 100) /
                                100) *
                              Number(data.get("quantity")),
                          });
                        }}
                      >
                        <Fields fields={[...fields, quantity(1)]} />
                      </div>
                      {add && (
                        <div className="row quote">
                          <b>Итого</b>
                          <strong aria-live="polite">
                            {money(
                              quote?.id === id ? quote.total : selected.price,
                            )}
                          </strong>
                        </div>
                      )}
                    </Submit>
                  );
                }}
              </Load>
            )}
          </>
        );
      }}
    </Load>
  );
}
export function Order() {
  const { id } = useParams(),
    path = "orders/" + id,
    state = useData(path),
    go = useNavigate();
  const { open, admin, refresh } = useApp(),
    { edit, confirm } = useActions();
  return (
    <Load state={state}>
      {(o) => (
        <>
          <div className="row">
            <Link to="/orders">← Заказы</Link>
            {!admin && <Link to="/">Продолжить покупки →</Link>}
          </div>
          <Heading title={o.number}>
            <Status order={o} />
            <Btn icon="refresh" title="Обновить заказ" onClick={refresh} />
            {!o.ordered_at && (
              <Actions
                edit={() => open("Изменить заказ", <NewOrder order={o} />)}
                remove={() =>
                  confirm("Удалить заказ?", o.number, path, "DELETE", () =>
                    go("/orders"),
                  )
                }
              />
            )}
          </Heading>
          <section className="card pad">
            <Pairs
              data={{
                Клиент: o.customer.name,
                Создан: date(o.created_at),
                Подтверждён: date(o.ordered_at),
                Комментарий: o.comment || "—",
              }}
            />
          </section>
          <section className="card">
            <div className="row pad">
              <h2>Позиции заказа</h2>
              {!o.ordered_at && (
                <Btn
                  icon="plus"
                  onClick={() =>
                    open("Новая позиция", <AddItem path={path + "/items"} />)
                  }
                >
                  Добавить
                </Btn>
              )}
            </div>
            <Table
              heads={["Изделие", "Количество", "Цена", "Сумма", ""]}
              rows={(o.items || []).map((it) => {
                const url = path + "/items/" + it.id;
                return [
                  <Link to={"/products/" + it.product.id}>
                    {it.product.name} · #{it.product.id}
                  </Link>,
                  it.quantity,
                  money(it.unit_price),
                  money(it.unit_price * it.quantity),
                  !o.ordered_at && (
                    <Actions
                      edit={() =>
                        edit(
                          "Количество",
                          [quantity(it.quantity)],
                          url,
                          "PATCH",
                        )
                      }
                      remove={() =>
                        confirm("Убрать позицию?", it.product.name, url)
                      }
                    />
                  ),
                ];
              })}
            />
            <div className="row pad">
              <h2>Итого · {money(o.total_price)}</h2>
              {!admin && !o.ordered_at && (
                <p>
                  Черновик уже виден администратору. До подтверждения его можно
                  изменить.
                </p>
              )}
              {admin && !o.ordered_at && (
                <Btn
                  className="primary"
                  disabled={!o.items?.length}
                  onClick={() =>
                    confirm(
                      "Подтвердить заказ?",
                      "После подтверждения сумма фиксируется. Изменить или удалить заказ будет нельзя.",
                      path + "/place",
                      "POST",
                    )
                  }
                >
                  Подтвердить заказ
                </Btn>
              )}
            </div>
          </section>
        </>
      )}
    </Load>
  );
}
