import { ConstraintEditor } from "./function-picker";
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
import { parameterPairs } from "./parameter-labels";
import { Param } from "./directory";
import { Brewing } from "./brewing";
import { RuleHelp } from "./configuration";
import { RecordDetails } from "./records";
import { Recipe } from "./recipe";
export function Catalog() {
  const classes = useData("classes");
  const [query, setQuery] = useSearchParams();
  const term = query.get("q") || "",
    beer = query.get("beer") === "1",
    kind = query.get("kind"),
    classID = query.get("class");
  const filters = query.getAll("filter");
  const endpoint = classID
    ? "classes/" + classID + "/products/search"
    : "products/search";
  const state = useData(
    filters.length
      ? endpoint + "?" + new URLSearchParams(filters.map((v) => ["filter", v]))
      : classID
        ? "classes/products/" + classID
        : "products",
    true,
  );
  const { open, admin } = useApp();
  function filter(key, value) {
    const q = new URLSearchParams(query);
    if (value) q.set(key, value);
    else q.delete(key);
    if (key === "class") q.delete("filter");
    setQuery(q, { replace: true });
  }
  return (
    <>
      <Heading title="Каталог изделий">
        {admin && (
          <Btn
            icon="plus"
            className="primary"
            onClick={() => open("Новое изделие", <Editor />)}
          >
            Новое изделие
          </Btn>
        )}
      </Heading>
      <section className="card">
        <div className="tools pad">
          <Search
            value={term}
            set={(v) => filter("q", v)}
            placeholder="Название, номер или сорт"
          />
          <Btn
            className={beer ? "active" : ""}
            aria-pressed={beer}
            onClick={() => filter("beer", beer ? "" : "1")}
          >
            {beer ? "✓ " : ""}Только витрина
          </Btn>
          <select
            aria-label="Вид изделия"
            value={kind || ""}
            onChange={(e) => filter("kind", e.target.value)}
          >
            <option value="">Все виды</option>
            {Object.entries(kinds).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </select>
          <select
            aria-label="Класс"
            value={classID || ""}
            onChange={(e) => filter("class", e.target.value)}
          >
            <option value="">Все классы</option>
            {classes.data?.map((x) => (
              <option key={x.id} value={x.id}>
                {x.name}
              </option>
            ))}
          </select>
          <Btn
            onClick={() =>
              open(
                "Поиск по параметрам",
                <Submit
                  label="Применить"
                  save={(fd) => {
                    const q = new URLSearchParams(query);
                    q.append(
                      "filter",
                      fd.get("field") +
                        ":" +
                        fd.get("op") +
                        ":" +
                        fd.get("value"),
                    );
                    setQuery(q);
                  }}
                >
                  <Fields
                    fields={[
                      [
                        "field",
                        "Имя параметра",
                        "text",
                        "",
                        true,
                        { list: "fields" },
                      ],
                      [
                        "op",
                        "Условие",
                        classID
                          ? [
                              ["eq", "="],
                              ["ne", "≠"],
                              ["gt", ">"],
                              ["ge", "≥"],
                              ["lt", "<"],
                              ["le", "≤"],
                            ]
                          : [["eq", "="]],
                        "eq",
                        true,
                      ],
                      ["value", "Значение", "text", "", true],
                    ]}
                  />
                  <datalist id="fields">
                    {classes.data
                      ?.filter((c) => !classID || c.id === +classID)
                      .flatMap((c) => [
                        ...(c.range_parameters || []),
                        ...(c.enum_parameters || []),
                      ])
                      .map((p, i) => (
                        <option key={i} value={p.field_name} />
                      ))}
                  </datalist>
                  {!classID && (
                    <p>Выберите класс в каталоге, чтобы искать по диапазону.</p>
                  )}
                </Submit>,
              )
            }
          >
            + Фильтр
          </Btn>
          {filters.map((v, i) => (
            <Btn
              key={i}
              icon="close"
              onClick={() => {
                const q = new URLSearchParams(query);
                q.delete("filter");
                filters.forEach((s, j) => {
                  if (i !== j) q.append("filter", s);
                });
                setQuery(q);
              }}
            >
              {v}
            </Btn>
          ))}
        </div>
        <Load state={state}>
          {(rows) => (
            <Table
              heads={[
                "Изделие",
                "Класс",
                "Вид",
                "Назначение",
                "Цена",
                "Управление",
              ]}
              rows={rows
                .filter(
                  (p) =>
                    (!beer ||
                      (p.is_final_product &&
                        !p.is_archived &&
                        p.kind !== "variant")) &&
                    (!kind || kind === p.kind) &&
                    (!classID || +classID === p.class?.id) &&
                    (/^#\d+$/.test(term.trim())
                      ? p.id === Number(term.trim().slice(1))
                      : [
                          p.name,
                          p.id,
                          p.class?.name,
                          JSON.stringify(p.parameters),
                        ]
                          .join(" ")
                          .toLowerCase()
                          .replaceAll("ё", "е")
                          .includes(
                            term.trim().toLowerCase().replaceAll("ё", "е"),
                          )),
                )
                .map((p) => [
                  <Link to={"/products/" + p.id}>
                    {p.name} · #{p.id}
                  </Link>,
                  p.class?.name,
                  <span
                    className={
                      "badge " + (p.kind === "template" ? "amber" : "")
                    }
                  >
                    {kinds[p.kind]}
                  </span>,
                  p.is_archived
                    ? "В архиве"
                    : p.is_final_product
                      ? "Готовое изделие"
                      : p.is_purchased
                        ? "Закупка"
                        : "Компонент",
                  money(p.price),
                  <div className="tools">
                    {p.is_final_product && (
                      <Link to={"/products/" + p.id + "?tab=operations"}>
                        Техкарта
                      </Link>
                    )}
                    <Link to={"/products/" + p.id + "?tab=materials"}>
                      Состав
                    </Link>
                    {p.kind === "template" && (
                      <>
                        <Link
                          to={"/products/" + p.id + "?tab=config/constraints"}
                        >
                          Правила
                        </Link>
                        <Link to={"/products/" + p.id + "?tab=bom-positions"}>
                          Условия
                        </Link>
                      </>
                    )}
                    {p.kind === "variant" && (
                      <Link to={"/products/" + p.id + "?tab=specification"}>
                        Спецификация
                      </Link>
                    )}
                  </div>,
                ])}
            />
          )}
        </Load>
      </section>
    </>
  );
}
function Editor({ x = {} }) {
  const classes = useData("classes"),
    products = useData("products", true);
  const [classID, select] = useState(x.class?.id),
    [kind, choose] = useState(x.kind || "simple");
  const template = kind === "template",
    patch = !!x.id;
  const cl = classes.data?.find((c) => c.id === classID);
  const params = [
    ...(cl?.range_parameters || []),
    ...(cl?.enum_parameters || []),
  ];
  return (
    <Load state={classes}>
      {(rows) => (
        <Load state={products}>
          {(all) => {
            const fields = [
              ["name", "Название", "text", x.name, true],
              ["description", "Описание и вкус", "memo", x.description],
              [
                "is_archived",
                "Снять с витрины",
                "bool",
                x.is_archived ?? false,
              ],
              [
                "kind",
                "Вид",
                Object.entries(kinds).filter(([k]) => k !== "variant"),
                kind,
                true,
                { onChange: (e) => choose(e.target.value) },
              ],
              [
                "class_id",
                "Класс",
                options(rows),
                classID,
                true,
                { onChange: (e) => select(+e.target.value) },
              ],
              [
                "base_id",
                "Базовое изделие",
                options(all.filter((y) => y.id !== x.id)),
                x.base_product?.id,
              ],
              ["amount", "Количество", "number", x.amount, false, { min: 0 }],
              ["units", "Единица", "text", x.units],
              [
                "price",
                "Цена, ₽",
                "number",
                x.price ?? 0,
                true,
                { min: 0, step: 0.01 },
              ],
              ["is_purchased", "Закупается", "bool", x.is_purchased ?? false],
              !template && [
                "is_final_product",
                "Готовая продукция",
                "bool",
                x.is_final_product ?? false,
              ],
            ];
            return (
              <Submit
                save={(fd) => {
                  const body = read(fd, fields);
                  if (template) body.is_final_product = true;
                  const fixed = Object.create(null),
                    config = Object.create(null);
                  params.forEach((p, i) => {
                    const k = p.field_name,
                      v = fd.get("v" + i),
                      mode = fd.get("mode" + i);
                    if (template && mode !== "fixed")
                      config[k] = { required: mode === "required" };
                    else if (v != null && v !== "")
                      fixed[k] = p.enum_type === "string" ? v : Number(v);
                    if (
                      patch &&
                      v == null &&
                      (!template || mode === "fixed") &&
                      p.enum_type
                    )
                      throw Error("Дождитесь загрузки значений");
                  });
                  if (patch) {
                    for (const k of Object.keys(body)) {
                      const old =
                        k === "class_id"
                          ? x.class?.id
                          : k === "base_id"
                            ? x.base_product?.id
                            : x[k];
                      if (body[k] === old) delete body[k];
                    }
                    if (!fd.get("base_id") && x.base_product)
                      body.base_id = null;
                    for (const [next, prev] of [
                      [fixed, x.parameters],
                      [config, x.configurable_parameters],
                    ]) {
                      for (const [key, val] of Object.entries(prev || {})) {
                        if (!(key in next)) next[key] = null;
                        else if (
                          JSON.stringify(next[key]) === JSON.stringify(val)
                        )
                          delete next[key];
                      }
                    }
                  }
                  if (Object.keys(fixed).length) body.parameters = fixed;
                  if (template && Object.keys(config).length)
                    body.configurable_parameters = config;
                  if (!Object.keys(body).length) throw Error("Нет изменений");
                  return api(
                    "products" + (patch ? "/" + x.id : ""),
                    patch ? "PATCH" : "POST",
                    body,
                  );
                }}
              >
                <Fields fields={fields} />
                {!!params.length && <h3>Параметры класса</h3>}
                {params.map((p, i) => (
                  <Param
                    key={classID + "-" + i}
                    p={p}
                    index={i}
                    template={template}
                    x={x}
                  />
                ))}
              </Submit>
            );
          }}
        </Load>
      )}
    </Load>
  );
}
function Tree({ rows, modify }) {
  return rows?.length ? (
    <ul className="tree">
      {rows.map((x, i) => (
        <li key={i}>
          <div className="row">
            <Link to={"/products/" + x.material.id}>{x.material.name}</Link>
            <span>
              {x.material_amount} {x.material.units} {x.base ? "· база" : ""}
            </span>
            {modify?.(x)}
          </div>
          {x.materials?.length > 0 && <Tree rows={x.materials} />}
        </li>
      ))}
    </ul>
  ) : (
    <div className="empty">Состав пуст</div>
  );
}
function Norms({ rows }) {
  return (
    <>
      <h3>Сводный расход</h3>
      <Table
        heads={["Материал", "Количество", "Стоимость"]}
        rows={(rows || []).map((x) => [
          x.material.name,
          x.total_amount + " " + (x.material.units || ""),
          money(x.total_cost),
        ])}
      />
    </>
  );
}
function Rules({ p, rules }) {
  const path = "products/" + p.id;
  const { open } = useApp();
  function rule(code = "", r = {}) {
    open(
      "Ограничение шаблона",
      <ConstraintEditor key={code || "new"} product={p} code={code} rule={r} />,
    );
  }
  return (
    <>
      <p>
        Доступные поля:{" "}
        {[
          ...Object.keys(p.parameters || {}),
          ...Object.keys(p.configurable_parameters || {}),
        ].join(", ") || "нет параметров"}
        . Проверка должна возвращать логическое значение.
      </p>
      <RuleHelp product={p} />
      <Btn icon="plus" onClick={() => rule()}>
        Правило
      </Btn>
      {Object.entries(rules || {}).map(([k, v]) => (
        <div key={k} className="row">
          <div>
            <h3>{k}</h3>
            <code>
              {v.when && v.when + " → "}
              {v.assert}
            </code>
            <p>{v.message}</p>
          </div>
          <Actions
            edit={() => rule(k, v)}
            remove={() =>
              open(
                "Удалить правило?",
                <Submit
                  danger
                  label="Удалить"
                  save={() =>
                    api(path, "PATCH", { constraints: { [k]: null } })
                  }
                >
                  <p>{k}</p>
                </Submit>,
              )
            }
          />
        </div>
      ))}
    </>
  );
}
function Details({ p, tab, q }) {
  const path = "products/" + p.id + "/",
    { admin, open } = useApp(),
    { edit, confirm } = useActions();
  const calculated = [
    "materials/norms",
    "operations",
    "specification",
  ].includes(tab);
  const target =
    tab === "usage"
      ? "materials/" + p.id + "/products"
      : path + tab + (calculated ? "?quantity=" + q : "");
  const state = useData(
    tab && tab !== "bom-positions" ? target : null,
    tab === "history" || tab === "usage",
  );
  const products = useData(
    tab === "materials" && admin ? "products" : null,
    true,
  );
  const fields = (x) => [
    [
      "material_amount",
      "Норма расхода",
      "number",
      x?.material_amount ?? 1,
      true,
      { min: 0.001 },
    ],
    ["base", "Базовый компонент", "bool", x?.base ?? false],
  ];
  if (!tab)
    return (
      <>
        <Pairs
          data={{
            Класс: p.class?.name,
            Вид: kinds[p.kind],
            Цена: money(p.price),
            Описание: p.description || "—",
            Количество: p.amount && p.amount + " " + (p.units || ""),
            Закупается: p.is_purchased ? "Да" : "Нет",
            "Готовое изделие": p.is_final_product ? "Да" : "Нет",
            База: p.base_product?.name,
            Шаблон: p.template_id && (
              <Link to={"/products/" + p.template_id}>#{p.template_id}</Link>
            ),
          }}
        />
        <h3>Параметры</h3>
        <Pairs
          data={parameterPairs({
            ...p.parameters,
            ...Object.fromEntries(
              Object.entries(p.configurable_parameters || {}).map(([k, v]) => [
                k,
                v.required ? "Обязательный выбор" : "По желанию",
              ]),
            ),
          })}
        />
      </>
    );
  if (tab === "bom-positions") return <Recipe product={p} />;
  return (
    <Load state={state}>
      {(data) => {
        switch (tab) {
          case "materials":
            return (
              <>
                {admin && (
                  <Load state={products}>
                    {(rows) => (
                      <Btn
                        icon="plus"
                        onClick={() =>
                          edit(
                            "Новый компонент",
                            [
                              [
                                "material_id",
                                "Материал",
                                options(rows.filter((x) => x.id !== p.id)),
                                "",
                                true,
                              ],
                              ...fields(),
                            ],
                            target,
                          )
                        }
                      >
                        Компонент
                      </Btn>
                    )}
                  </Load>
                )}
                <Tree
                  rows={data}
                  modify={
                    admin
                      ? (x) => (
                          <Actions
                            edit={() =>
                              edit(
                                x.material.name,
                                fields(x),
                                target + "/" + x.material.id,
                                "PATCH",
                                (changes) => ({
                                  material_amount: x.material_amount,
                                  base: x.base,
                                  ...changes,
                                }),
                              )
                            }
                            remove={() =>
                              confirm(
                                "Убрать компонент?",
                                x.material.name,
                                target + "/" + x.material.id,
                              )
                            }
                          />
                        )
                      : null
                  }
                />
              </>
            );
          case "materials/norms":
            return <Norms rows={data} />;
          case "specification":
            return (
              <>
                <h3>Фактический состав</h3>
                <Tree rows={data.tree} />
                <Norms rows={data.material_norms} />
              </>
            );
          case "usage":
            return (
              <Table
                heads={["Изделие", "Расход"]}
                rows={data.map((x) => [
                  <Link to={"/products/" + x.product.id}>
                    {x.product.name}
                  </Link>,
                  x.material_amount,
                ])}
              />
            );
          case "operations":
            return (
              <>
                <Pairs
                  data={{
                    Материалы: money(data.cost_breakdown?.materials_cost),
                    Труд: money(data.cost_breakdown?.labor_cost),
                    Параметры: money(data.cost_breakdown?.parameters_cost),
                    Итого: money(data.total_cost),
                  }}
                />
                <Table
                  heads={["Шаг", "Операция", "Оборудование", "Чел.-ч"]}
                  rows={(data.operations || []).map((x) => [
                    x.step_number,
                    x.name,
                    x.equipment?.name,
                    x.labor_cost,
                  ])}
                />
                <Norms rows={data.material_norms} />
              </>
            );
          case "history":
            return (
              <>
                {admin && (
                  <Btn
                    icon="plus"
                    onClick={() =>
                      edit(
                        "Запись в истории",
                        [["changes", "Что изменилось", "memo", "", true]],
                        target,
                      )
                    }
                  >
                    Записать изменение
                  </Btn>
                )}
                <Table
                  heads={["Дата", "Изменение"]}
                  rows={data.map((x) => [
                    date(x.created_at),
                    <Btn
                      onClick={() =>
                        open(
                          "Запись истории",
                          <RecordDetails path={"history/" + x.id} />,
                        )
                      }
                    >
                      {x.changes}
                    </Btn>,
                  ])}
                />
              </>
            );
          case "config/constraints":
            return <Rules p={p} rules={data.constraints} />;
        }
      }}
    </Load>
  );
}
export function Product() {
  const { id } = useParams(),
    path = "products/" + id,
    state = useData(path),
    go = useNavigate();
  const { admin, open } = useApp(),
    { confirm } = useActions();
  const [section] = useSearchParams();
  const [tab, set] = useState(section.get("tab") || ""),
    [q, quantity] = useState(1);
  return (
    <Load state={state}>
      {(p) => {
        const tabs = {
          "": "Карточка",
          materials: "Состав",
          "materials/norms": "Расход",
          operations: "Техкарта",
          usage: "Применяемость",
          history: "История",
          ...(p.kind === "template" &&
            admin && {
              "config/constraints": "Ограничения",
              "bom-positions": "Условный состав",
            }),
          ...(p.kind === "variant" && { specification: "Спецификация" }),
        };
        if (!admin) {
          delete tabs.operations;
          delete tabs.usage;
          delete tabs.history;
          delete tabs["materials/norms"];
        }
        const active = Object.hasOwn(tabs, tab) ? tab : "";
        return (
          <>
            <Link to="/products">← Каталог</Link>
            <Heading title={p.name}>
              {admin && (
                <Actions
                  edit={
                    p.kind !== "variant"
                      ? () => open("Изменить изделие", <Editor x={p} />)
                      : null
                  }
                  remove={() =>
                    confirm("Удалить изделие?", p.name, path, "DELETE", () =>
                      go("/products"),
                    )
                  }
                />
              )}
            </Heading>
            <section className="card pad">
              <div className="tools tabs">
                {Object.entries(tabs).map(([k, v]) => (
                  <Btn
                    className={active === k ? "active" : ""}
                    key={k}
                    onClick={() => set(k)}
                  >
                    {v}
                  </Btn>
                ))}
              </div>
              {["materials/norms", "operations", "specification"].includes(
                active,
              ) && (
                <form
                  className="tools"
                  onSubmit={(e) => {
                    e.preventDefault();
                    quantity(+e.target.elements.qty.value);
                  }}
                >
                  Количество{" "}
                  <input
                    type="number"
                    name="qty"
                    min=".001"
                    step="any"
                    required
                    defaultValue={q}
                  />
                  <button>Рассчитать</button>
                </form>
              )}
              <Details p={p} tab={active} q={q} />
              {!admin && !active && p.is_final_product && (
                <Brewing product={p} />
              )}
            </section>
          </>
        );
      }}
    </Load>
  );
}
