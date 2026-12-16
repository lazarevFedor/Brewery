import React, { useState } from "react";
import { RecordDetails } from "./records";
import { Link } from "react-router-dom";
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
  Search,
  options,
  read,
  Actions,
  useActions,
  enc,
  Pairs,
} from "./ui";
export function Gate() {
  return (
    <section className="card pad">
      <p>Раздел доступен администратору.</p>
      <Btn className="primary" onClick={useApp().login}>
        Войти
      </Btn>
    </section>
  );
}
export const valuesPath = (p) =>
  "enums/value?" +
  new URLSearchParams({ field_name: p.field_name, enum_type: p.enum_type });
const params = (x) =>
  [...(x.range_parameters || []), ...(x.enum_parameters || [])]
    .map((p) => p.field_name)
    .join(", ") || "—";
function ParameterPicker({ item, mode }) {
  const ranges = useData("range"),
    enums = useData("classes/parameters?type=enum");
  const aggregate = mode === "aggregates";
  const fields = [
    ["name", "Название", "text", item.name, true],
    ["description", "Описание", "memo", item.description],
  ];
  return (
    <Load state={ranges}>
      {(r) => (
        <Load state={enums}>
          {(e) => (
            <Submit
              save={(fd) => {
                const payload = Object.fromEntries(
                  ["range", "enum"].map((k) => [
                    k + "_param_ids",
                    fd.getAll(k).map(Number),
                  ]),
                );
                if (aggregate)
                  return api(
                    mode + (item.id ? "/" + item.id : ""),
                    item.id ? "PATCH" : "POST",
                    { ...read(fd, fields), ...payload },
                  );
                return api(
                  "classes/parameters/" + mode + "/" + item.id,
                  "PATCH",
                  payload,
                );
              }}
            >
              {aggregate && <Fields fields={fields} />}
              {[
                ["range", "Числовые", r],
                ["enum", "Перечисления", e],
              ].map(([k, title, rows]) => (
                <div key={k}>
                  <h3>{title}</h3>
                  {rows.map((p) => {
                    const exists = (item[k + "_parameters"] || []).some(
                      (a) => a.id === p.id,
                    );
                    if (!aggregate && exists !== (mode === "exclude"))
                      return null;
                    return (
                      <label key={p.id} className="check">
                        <input
                          type="checkbox"
                          name={k}
                          value={p.id}
                          defaultChecked={aggregate && exists}
                        />
                        {p.field_name} · #{p.id}
                      </label>
                    );
                  })}
                </div>
              ))}
            </Submit>
          )}
        </Load>
      )}
    </Load>
  );
}
export function Param({ p, index, x, template }) {
  const key = p.field_name,
    c = x.configurable_parameters?.[key];
  const [mode, set] = useState(
    c ? (c.required ? "required" : "optional") : "fixed",
  );
  const values = useData(p.enum_type ? valuesPath(p) : null);
  const v = x.parameters?.[key];
  return (
    <div className="param">
      <strong>
        {key} {p.unit}
      </strong>
      {template && (
        <select
          name={"mode" + index}
          aria-label={"Режим " + key}
          value={mode}
          onChange={(e) => set(e.target.value)}
        >
          <option value="fixed">Фиксированный</option>
          <option value="required">Выбор обязателен</option>
          <option value="optional">Выбор по желанию</option>
        </select>
      )}
      {(!template || mode === "fixed") &&
        (p.enum_type ? (
          <Load state={values}>
            {(rows) => (
              <select
                name={"v" + index}
                aria-label={key}
                defaultValue={v ?? ""}
              >
                <option value="">Без значения</option>
                {rows
                  .filter((y) => y.parameter.id === p.id)
                  .map((y) => (
                    <option key={y.id} value={y.value}>
                      {y.value}
                    </option>
                  ))}
              </select>
            )}
          </Load>
        ) : (
          <input
            name={"v" + index}
            type="number"
            aria-label={key}
            min={p.min_val}
            max={p.max_val}
            step="any"
            placeholder={p.min_val + "…" + p.max_val}
            defaultValue={v}
          />
        ))}
    </div>
  );
}
function OperationEditor({ x }) {
  const [out, setOut] = useState(x.materials?.output_product?.id);
  const composition = useData(out ? "products/" + out + "/materials" : null);
  const [classId, choose] = useState(x.operation_class?.id);
  const classes = useData("classes"),
    equipment = useData("equipment", true),
    products = useData("products", true);
  return (
    <Load state={classes}>
      {(c) => (
        <Load state={equipment}>
          {(eq) => (
            <Load state={products}>
              {(p) => {
                const cls = c.find((v) => v.id === classId);
                const subtree = (name) => {
                  const root = c.find((v) => v.name === name);
                  return root ? [root, ...hierarchy(c, root.id)] : [];
                };
                const operations = subtree("operation"),
                  professions = subtree("profession");
                if (!operations.length || !professions.length)
                  return (
                    <p>
                      В разделе «Классы» создайте ветки <code>operation</code>{" "}
                      для операций и <code>profession</code> для профессий.{" "}
                      <Link to="/classes">К классам →</Link>
                    </p>
                  );
                if (!eq.length)
                  return (
                    <p>
                      Сначала добавьте оборудование.{" "}
                      <Link to="/equipment">К оборудованию →</Link>
                    </p>
                  );

                const parameters = [
                  ...(cls?.range_parameters || []),
                  ...(cls?.enum_parameters || []),
                ];
                const key = (t) => JSON.stringify([t.name, t.work_center]);
                const fields = [
                  ["name", "Название", "text", x.name, true],
                  ["description", "Описание", "memo", x.description],
                  [
                    "operation_class_id",
                    "Класс операции",
                    options(operations),
                    x.operation_class?.id,
                    true,
                    { onChange: (e) => choose(+e.target.value) },
                  ],
                  [
                    "profession_id",
                    "Профессия",
                    options(professions),
                    x.profession?.id,
                    true,
                  ],
                  [
                    "equipment",
                    "Оборудование",
                    eq.map((t) => [key(t), t.name + " · " + t.work_center]),
                    x.equipment && key(x.equipment),
                    true,
                  ],
                  [
                    "step_number",
                    "Номер шага",
                    "number",
                    x.step_number ?? 1,
                    true,
                    { min: 1, step: 1 },
                  ],
                  [
                    "labor_cost",
                    "Трудозатраты, чел.-ч",
                    "number",
                    x.labor_cost ?? 0,
                    true,
                    { min: 0 },
                  ],
                  [
                    "product_id",
                    "Выходное изделие",
                    options(p),
                    x.materials?.output_product?.id,
                    true,
                    { onChange: (e) => setOut(+e.target.value) },
                  ],
                  [
                    "material_id",
                    "Входной материал",
                    options(
                      (composition.data || []).map((row) => row.material),
                    ),
                    x.materials?.input_material?.id,
                    true,
                    {
                      "data-source":
                        "source" + out + (composition.data?.length || 0),
                    },
                  ],
                ];
                return (
                  <Submit
                    save={(fd) => {
                      const { material_id, product_id, equipment, ...body } =
                        read(fd, fields, !!x.id);
                      const patch = Object.create(null);
                      parameters.forEach((param, i) => {
                        const raw = fd.get("v" + i);
                        if (raw === null)
                          throw Error(
                            "Дождитесь загрузки значений перечислений",
                          );
                        const old = x.parameters?.[param.field_name];
                        const value =
                          raw === ""
                            ? null
                            : param.enum_type === "string"
                              ? raw
                              : Number(raw);
                        if (
                          value !== (old ?? null) ||
                          (value !== null && classId !== x.operation_class?.id)
                        )
                          patch[param.field_name] = value;
                      });
                      if (Object.keys(patch).length) body.parameters = patch;
                      if (equipment) {
                        const [name, work_center] = JSON.parse(equipment);
                        body.equipment = { name, work_center };
                      }
                      if (material_id || product_id)
                        body.materials = {
                          material_id: +fd.get("material_id"),
                          product_id: +fd.get("product_id"),
                        };
                      return api(
                        "operations" + (x.id ? "/" + x.id : ""),
                        x.id ? "PATCH" : "POST",
                        body,
                      );
                    }}
                  >
                    <Fields fields={fields} />
                    {composition.error && (
                      <p className="error">{composition.error}</p>
                    )}
                    {out && composition.data?.length === 0 && (
                      <p>
                        Сначала добавьте материал в обычный состав выходного
                        изделия.{" "}
                        <Link to={"/products/" + out + "?tab=materials"}>
                          К составу →
                        </Link>
                      </p>
                    )}
                    {classId && <h3>Параметры операции</h3>}
                    {classId && !parameters.length && (
                      <p>У этого класса нет параметров.</p>
                    )}
                    {parameters.map((p, i) => (
                      <Param key={classId + ":" + i} p={p} index={i} x={x} />
                    ))}
                  </Submit>
                );
              }}
            </Load>
          )}
        </Load>
      )}
    </Load>
  );
}
export { Formula } from "./configuration";
function hierarchy(rows, parent = null, level = 0) {
  return rows
    .filter((x) => (x.parent?.id ?? null) === parent)
    .flatMap((x) => [{ ...x, level }, ...hierarchy(rows, x.id, level + 1)]);
}
const titles = {
  customers: "Клиент",
  classes: "Класс",
  range: "Числовой параметр",
  enums: "Перечисление",
  values: "Значение",
  equipment: "Оборудование",
  operations: "Операция",
  aggregates: "Агрегат",
};
export function Directory({ page, title }) {
  const [term, set] = useState(""),
    [tab, switchTo] = useState(page),
    [param, choose] = useState(null);
  const { admin, open } = useApp(),
    { edit, confirm } = useActions();
  const t = param ? "values" : tab,
    access = admin;
  const blocked = !admin && ["range", "aggregates"].includes(page);
  const [fieldFilter, setFieldFilter] = useState("");
  const state = useData(
    blocked
      ? null
      : param
        ? valuesPath(param)
        : t === "enums"
          ? fieldFilter
            ? "enums?field_name=" + enc(fieldFilter)
            : "classes/parameters?type=enum"
          : t === "range" && fieldFilter
            ? "range?field_name=" + enc(fieldFilter)
            : t,
    ["customers", "equipment", "operations"].includes(t),
  );
  const [selected, pick] = useState("");
  const assortment = useData(t === "operations" ? "products" : null, true);
  const classes = useData(t === "aggregates" && admin ? "classes" : null);
  const base = param ? "enums/value" : t;
  const url = (x) =>
    base +
    "/" +
    (t === "equipment" ? enc(x.name) + "/" + enc(x.work_center) : x.id);
  function change(x = {}) {
    const update = !!(x.name || x.id),
      heading = titles[t];
    const name = ["name", "Название", "text", x.name, true],
      field = ["field_name", "Имя поля", "text", x.field_name, true],
      unit = ["unit", "Единица измерения", "text", x.unit],
      inherit = ["inheritable", "Наследуемый", "bool", x.inheritable ?? false];
    if (t === "aggregates")
      return open(heading, <ParameterPicker item={x} mode={t} />);
    if (t === "operations") return open(heading, <OperationEditor x={x} />);
    const fields = {
      customers: [
        ["name", "Имя или организация", "text", x.name, true],
        ["contact", "Контакт", "text", x.contact],
      ],
      equipment: [
        name,
        ["work_center", "Рабочий центр", "text", x.work_center, true],
      ],
      classes: [
        name,
        [
          "parent_id",
          "Родительский класс",
          options((state.data || []).filter((y) => y.id !== x.id)),
          x.parent?.id,
        ],
      ],
      range: [
        !update && field,
        ["min_val", "Минимум", "number", x.min_val, true, { step: 1 }],
        ["max_val", "Максимум", "number", x.max_val, true, { step: 1 }],
        unit,
        [
          "price_per_unit",
          "Цена за единицу, ₽",
          "number",
          x.price_per_unit ?? 0,
          true,
          { min: 0, step: 0.01 },
        ],
        inherit,
      ],
      enums: [
        field,
        !update && [
          "enum_type",
          "Тип",
          [
            ["string", "Строка"],
            ["int", "Целое"],
            ["float", "Дробное"],
          ],
          "string",
          true,
        ],
        unit,
        inherit,
      ],
      values: [
        [
          "value",
          "Значение",
          param?.enum_type === "string" ? "text" : "number",
          x.value,
          true,
        ],
        ["position", "Позиция", "number", x.position ?? 1, true, { step: 1 }],
        [
          "price",
          "Цена, ₽",
          "number",
          x.price ?? 0,
          true,
          { min: 0, step: 0.01 },
        ],
      ],
    }[t];
    edit(
      heading,
      fields,
      update ? url(x) : base,
      update ? "PATCH" : "POST",
      (b) =>
        param && !update
          ? { ...b, enum_type: param.enum_type, parameter_id: param.id }
          : b,
    );
  }
  function actions(x) {
    return (
      <Actions
        edit={access ? () => change(x) : null}
        remove={
          access
            ? () =>
                confirm(
                  "Удалить запись?",
                  String(x.name ?? x.field_name ?? x.value),
                  url(x),
                )
            : null
        }
      >
        {["classes", "customers", "equipment", "operations"].includes(t) && (
          <Btn
            onClick={() =>
              open(
                "Карточка · " + (x.name || x.id),
                <RecordDetails path={url(x)} />,
              )
            }
          >
            Открыть
          </Btn>
        )}
        {t === "enums" && (
          <Btn
            onClick={() => {
              choose(x);
              set("");
            }}
          >
            Значения
          </Btn>
        )}
        {t === "classes" && <Link to={"/products?class=" + x.id}>Изделия</Link>}
        {admin &&
          t === "classes" &&
          ["apply", "exclude"].map((m) => (
            <Btn
              key={m}
              onClick={() =>
                open(
                  "Параметры · " + x.name,
                  <ParameterPicker mode={m} item={x} />,
                )
              }
            >
              {m === "apply" ? "+ Параметры" : "− Параметры"}
            </Btn>
          ))}
        {t === "aggregates" && (
          <Btn
            disabled={!classes.data}
            onClick={() =>
              open(
                "Применить к классу",
                <Submit
                  save={(fd) =>
                    api(
                      "aggregates/apply/" +
                        fd.get("class") +
                        "?aggregate_id=" +
                        x.id,
                      "PATCH",
                    )
                  }
                >
                  <Fields
                    fields={[
                      ["class", "Класс", options(classes.data), "", true],
                    ]}
                  />
                </Submit>,
              )
            }
          >
            Применить
          </Btn>
        )}
      </Actions>
    );
  }
  const columns = {
    customers: ["Клиент", "Контакт"],
    classes: ["Класс", "Параметры"],
    range: ["Поле", "Диапазон", "Цена за ед.", "Наследуется"],
    enums: ["Поле", "Тип", "Ед.", "Наследуется"],
    values: ["Значение", "Позиция", "Цена"],
    equipment: ["Название", "Рабочий центр"],
    aggregates: ["Название", "Описание", "Параметры"],
    operations: [
      "Шаг",
      "Операция",
      "Сырьё → Изделие",
      "Оборудование",
      "Чел.-ч",
    ],
  };
  function row(x) {
    switch (t) {
      case "customers":
        return [x.name, x.contact];
      case "classes":
        return [
          <b style={{ paddingLeft: 18 * x.level }}>
            {x.level ? "↳ " : ""}
            {x.name}
          </b>,
          params(x),
        ];
      case "range":
        return [
          x.field_name,
          x.min_val + "…" + x.max_val + " " + (x.unit || ""),
          money(x.price_per_unit),
          x.inheritable ? "Да" : "Нет",
        ];
      case "enums":
        return [
          x.field_name,
          x.enum_type,
          x.unit,
          x.inheritable ? "Да" : "Нет",
        ];
      case "values":
        return [x.value, x.position, money(x.price)];
      case "equipment":
        return [x.name, x.work_center];
      case "aggregates":
        return [x.name, x.description, params(x)];
      case "operations":
        return [
          x.step_number,
          <Btn
            onClick={() =>
              open(
                x.name,
                <Pairs
                  data={{
                    Описание: x.description,
                    Класс: x.operation_class?.name,
                    Профессия: x.profession?.name,
                    Цех: x.equipment?.work_center,
                    ...x.parameters,
                  }}
                />,
              )
            }
          >
            {x.name}
          </Btn>,
          x.materials?.input_material?.name +
            " → " +
            x.materials?.output_product?.name,
          x.equipment?.name,
          x.labor_cost,
        ];
    }
  }
  return (
    <>
      <Heading title={param ? param.field_name : title}>
        {access && (
          <Btn icon="plus" className="primary" onClick={() => change()}>
            Добавить
          </Btn>
        )}
      </Heading>
      {blocked ? (
        <Gate />
      ) : (
        <section className="card">
          <div className="pad tools">
            {page === "range" &&
              ["range", "enums"].map((k) => (
                <Btn
                  key={k}
                  className={t === k ? "active" : ""}
                  onClick={() => {
                    switchTo(k);
                    choose(null);
                    set("");
                  }}
                >
                  {k === "range" ? "Числовые" : "Перечисления"}
                </Btn>
              ))}
            <Search
              value={term}
              set={set}
              placeholder={t === "operations" ? "Пиво или операция" : "Поиск"}
            />
            {["range", "enums"].includes(t) && (
              <form
                className="tools"
                onSubmit={(e) => {
                  e.preventDefault();
                  setFieldFilter(e.target.elements.field.value.trim());
                  set("");
                }}
              >
                <input
                  name="field"
                  aria-label="Точное имя параметра"
                  placeholder="Точное имя параметра"
                />
                <button>Найти поле</button>
                {fieldFilter && (
                  <Btn onClick={() => setFieldFilter("")}>Сбросить фильтр</Btn>
                )}
              </form>
            )}
            {t === "operations" && (
              <>
                <select
                  aria-label="Фильтр по изделию"
                  value={selected}
                  onChange={(e) => pick(e.target.value)}
                >
                  <option value="">Все изделия</option>
                  {assortment.data
                    ?.filter((p) => !p.is_archived && p.kind !== "variant")
                    .sort(
                      (a, b) =>
                        Number(b.is_final_product) -
                          Number(a.is_final_product) ||
                        a.name.localeCompare(b.name, "ru"),
                    )
                    .map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name} · #{p.id}
                      </option>
                    ))}
                </select>
                {selected && (
                  <>
                    <Link to={"/products/" + selected}>Карточка изделия</Link>
                    <Link to={"/products/" + selected + "?tab=operations"}>
                      Техкарта
                    </Link>
                  </>
                )}
              </>
            )}
            {classes.error && <span className="error">{classes.error}</span>}
          </div>
          <Load state={state}>
            {(rows) => (
              <Table
                heads={[...columns[t], ""]}
                rows={(t === "classes" ? hierarchy(rows) : rows)
                  .filter(
                    (x) =>
                      (t !== "operations" ||
                        !selected ||
                        x.materials?.output_product?.id === Number(selected)) &&
                      JSON.stringify(x)
                        .toLowerCase()
                        .replaceAll("ё", "е")
                        .includes(
                          term.trim().toLowerCase().replaceAll("ё", "е"),
                        ),
                  )
                  .sort((a, b) =>
                    t === "operations" && selected
                      ? a.step_number - b.step_number
                      : 0,
                  )
                  .map((x) => [...row(x), actions(x)])}
              />
            )}
          </Load>
        </section>
      )}
    </>
  );
}
