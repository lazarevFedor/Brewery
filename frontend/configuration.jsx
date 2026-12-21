import React, { useState } from "react";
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
  Search,
  Table,
} from "./ui";
import "./configuration.css";
export const examples = [
  {
    code: "DemoBetween",
    arguments: [
      { name: "value", type: "number" },
      { name: "lo", type: "number" },
      { name: "hi", type: "number" },
    ],
    result_type: "boolean",
    body: "value >= lo and value <= hi",
    description: "Проверяет, что дозировка находится в указанном диапазоне.",
  },
  {
    code: "DemoFruitDose",
    arguments: [{ name: "grams", type: "number" }],
    result_type: "boolean",
    body: "DemoBetween(grams, 10, 40)",
    description: "Пример допустимого количества фруктового пюре.",
  },
  {
    code: "DemoHopDose",
    arguments: [{ name: "grams", type: "number" }],
    result_type: "boolean",
    body: "DemoBetween(grams, 1, 3)",
    description: "Пример допустимого количества хмеля.",
  },
];
function FunctionEditor({
  value = { arguments: [], result_type: "boolean" },
  copy = false,
}) {
  const [args, setArgs] = useState(value.arguments || []);
  const enums = useData("classes/parameters?type=enum");
  const types = [
    ["number", "Число"],
    ["string", "Строка"],
    ["boolean", "Да / нет"],
    ["enum", "Перечисление"],
  ];
  const update = (i, patch) =>
    setArgs((a) => a.map((x, j) => (j === i ? { ...x, ...patch } : x)));
  return (
    <Submit
      save={async (fd) => {
        const code = fd.get("code").trim();
        const arguments_ = args.map((a) => ({
          name: a.name.trim(),
          type: a.type,
          ...(a.type === "enum"
            ? { enum_parameter_id: Number(a.enum_parameter_id) }
            : {}),
        }));
        if (arguments_.some((a) => !a.name))
          throw Error("Укажите имя каждого аргумента");
        if (new Set(arguments_.map((a) => a.name)).size !== args.length)
          throw Error("Имена аргументов должны отличаться");
        await api("config/functions/" + encodeURIComponent(code), "PUT", {
          arguments: arguments_,
          result_type: fd.get("result_type"),
          body: fd.get("body"),
        });
      }}
    >
      <Fields
        fields={[
          [
            "code",
            "Код функции",
            "text",
            copy ? "" : value.code,
            true,
            { readOnly: !!value.code && !copy },
          ],
          ["result_type", "Тип результата", types, value.result_type, true],
        ]}
      />
      <p>Аргументы вызываются в том же порядке, в котором перечислены здесь.</p>
      {args.map((a, i) => (
        <div className="function-argument" key={i}>
          <label>
            Имя
            <input
              required
              value={a.name}
              onChange={(e) => update(i, { name: e.target.value })}
            />
          </label>
          <label>
            Тип
            <select
              value={a.type}
              onChange={(e) => update(i, { type: e.target.value })}
            >
              {types.map(([v, n]) => (
                <option key={v} value={v}>
                  {n}
                </option>
              ))}
            </select>
          </label>
          {a.type === "enum" && (
            <label>
              Перечисление
              <Load state={enums}>
                {(rows) => (
                  <select
                    required
                    value={a.enum_parameter_id || ""}
                    onChange={(e) =>
                      update(i, { enum_parameter_id: +e.target.value })
                    }
                  >
                    <option value="">Выберите…</option>
                    {rows.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.field_name}
                      </option>
                    ))}
                  </select>
                )}
              </Load>
            </label>
          )}
          <Btn
            aria-label={"Удалить аргумент " + (i + 1)}
            onClick={() => setArgs(args.filter((_, j) => i !== j))}
          >
            ×
          </Btn>
        </div>
      ))}
      <Btn onClick={() => setArgs([...args, { name: "", type: "number" }])}>
        Добавить аргумент
      </Btn>
      <Fields
        fields={[
          [
            "body",
            "Формула",
            "memo",
            value.body,
            true,
            { rows: 5, placeholder: "value >= lo and value <= hi" },
          ],
        ]}
      />
      <p>
        Доступны арифметика, сравнения, and, or, not и вызовы сохранённых
        функций. Сервер проверит типы и зависимости при сохранении.
      </p>
    </Submit>
  );
}
export function Formula() {
  const state = useData("config/functions"),
    products = useData("products", true);
  const [term, set] = useState("");
  const { open } = useApp();
  return (
    <>
      <Heading title="Функции и ограничения">
        <Btn
          className="primary"
          onClick={() => open("Новая функция", <FunctionEditor />)}
        >
          Создать функцию
        </Btn>
      </Heading>
      <section className="card pad">
        <h2>Библиотека функций</h2>
        <p>
          Переиспользуемые формулы для проверки конфигураций. Изменение функции
          влияет на правила, которые её вызывают.
        </p>
        <Search value={term} set={set} placeholder="Код или формула" />
        <Load state={state}>
          {(rows) => {
            const filtered = rows.filter((x) =>
              (x.code + " " + x.body)
                .toLowerCase()
                .includes(term.toLowerCase()),
            );
            return (
              <div className="function-library">
                {filtered.length ? (
                  filtered.map((x) => (
                    <div className="function-card" key={x.code}>
                      <div className="row">
                        <h3>{x.code}</h3>
                        <span className="badge">{x.result_type}</span>
                      </div>
                      <p>
                        {x.arguments.length
                          ? x.arguments
                              .map((a) => a.name + " · " + a.type)
                              .join(", ")
                          : "Без аргументов"}
                      </p>
                      <code>{x.body}</code>
                      <div className="tools">
                        <Btn
                          onClick={() =>
                            open(x.code, <FunctionEditor value={x} />)
                          }
                        >
                          Изменить
                        </Btn>
                        <Btn
                          onClick={() =>
                            open(
                              "Копия функции",
                              <FunctionEditor value={x} copy />,
                            )
                          }
                        >
                          Копировать
                        </Btn>
                      </div>
                    </div>
                  ))
                ) : (
                  <p>Функции не найдены.</p>
                )}
              </div>
            );
          }}
        </Load>
        <details className="config-help">
          <summary>Примеры и синтаксис</summary>
          {examples.map((x) => (
            <div className="rule-card" key={x.code}>
              <strong>{x.code}</strong>
              <p>{x.description}</p>
              <code>{x.body}</code>
              <p>
                <Btn
                  onClick={() =>
                    open(
                      "Функция по примеру",
                      <FunctionEditor value={x} copy />,
                    )
                  }
                >
                  Использовать как основу
                </Btn>
              </p>
            </div>
          ))}
        </details>
      </section>
      <section className="card pad">
        <h2>Правила шаблонов</h2>
        <p>
          Правила проверяются при создании варианта в заказе. У каждого шаблона
          можно настроить условия, сообщения покупателю и состав.
        </p>
        <Load state={products}>
          {(rows) => (
            <Table
              heads={["Шаблон", "Параметры покупателя", ""]}
              rows={rows
                .filter((p) => p.kind === "template" && !p.is_archived)
                .map((p) => [
                  <Link to={"/products/" + p.id}>{p.name}</Link>,
                  Object.keys(p.configurable_parameters || {}).join(", "),
                  <div className="tools">
                    <Link to={"/products/" + p.id + "?tab=config/constraints"}>
                      Ограничения
                    </Link>
                    <Link to={"/products/" + p.id + "?tab=bom-positions"}>
                      Условный состав
                    </Link>
                  </div>,
                ])}
            />
          )}
        </Load>
      </section>
    </>
  );
}
export function RuleHelp({ product: p }) {
  const functions = useData("config/functions");
  return (
    <details className="config-help">
      <summary>Параметры и функции для выражения</summary>
      <p>
        Имена полей с пробелами записываются как params["имя поля"]. Правило
        применяется всегда, если условие применения не задано.
      </p>
      <p>
        Числовой пример · <code>DemoBetween(fruit_puree_g, 10, 40)</code>
      </p>
      <p>
        Условный пример · <code>fruit_profile == "Вишня"</code>. В проверке
        можно указать <code>fruit_puree_g &gt;= 15</code>.
      </p>
      <Load state={functions}>
        {(rows) => (
          <ul>
            {rows.map((f) => (
              <li key={f.code}>
                <code>
                  {f.code}({f.arguments.map((a) => a.name).join(", ")})
                </code>{" "}
                · {f.result_type}
              </li>
            ))}
          </ul>
        )}
      </Load>
      <Link to="/fn">Открыть библиотеку</Link>
    </details>
  );
}
