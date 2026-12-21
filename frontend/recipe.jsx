import { parameterLabel } from "./parameter-labels";
import React, { useState } from "react";
import { api, Btn, Load, useData, options, useApp } from "./ui";

function Select({ label, items, value, onChange }) {
  return (
    <select
      aria-label={label}
      value={value ?? ""}
      required
      onChange={(e) => onChange(e.target.value)}
    >
      <option value="">{label}</option>
      {items.map(([k, v]) => (
        <option key={k} value={k}>
          {v}
        </option>
      ))}
    </select>
  );
}
function Rule({ rule, change, remove, config }) {
  const numeric = !!rule.range_parameter_id;
  const param = rule.enum_parameter_id || rule.range_parameter_id;
  const fields = ["range", "enum"].flatMap((k) =>
    (config[k + "_parameters"] || []).map(({ parameter: p }) => [
      k + ":" + p.id,
      p.field_name,
    ]),
  );
  const values =
    config.enum_parameters?.find((x) => x.parameter.id === param)?.values || [];
  return (
    <div className="tools predicate">
      <Select
        label="Параметр"
        items={fields}
        value={param ? (numeric ? "range:" : "enum:") + param : ""}
        onChange={(v) => {
          const [k, id] = v.split(":");
          change(id ? { [k + "_parameter_id"]: +id, operator: "=" } : {});
        }}
      />
      <Select
        label="Сравнение"
        value={rule.operator}
        items={(numeric ? ["=", "<>", "<", "<=", ">", ">="] : ["=", "<>"]).map(
          (x) => [x, x],
        )}
        onChange={(operator) => change({ ...rule, operator })}
      />
      {numeric ? (
        <input
          type="number"
          aria-label="Порог"
          step=".001"
          required
          value={rule.numeric_value ?? ""}
          onChange={(e) =>
            change({
              ...rule,
              numeric_value: e.target.value === "" ? "" : +e.target.value,
            })
          }
        />
      ) : (
        <Select
          label="Значение"
          items={values.map((x) => [x.id, x.value])}
          value={rule.enum_value_id}
          onChange={(v) => change({ ...rule, enum_value_id: +v })}
        />
      )}
      <Btn icon="close" title="Убрать условие" onClick={remove} />
    </div>
  );
}
function Builder({ original, path, config, products, id }) {
  const [rows, set] = useState(() =>
    original.map(
      ({
        parent_product_id,
        material_id,
        material_amount,
        amount_parameter_id,
        base,
        groups,
      }) => ({
        parent_product_id,
        material_id,
        material_amount,
        amount_parameter_id,
        base,
        groups: groups || [],
      }),
    ),
  );
  const [busy, wait] = useState(false),
    [error, report] = useState("");
  const { refresh } = useApp();
  function update(fn) {
    const copy = structuredClone(rows);
    fn(copy);
    set(copy);
  }
  const choices = options(products);
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        if (
          !rows.length &&
          !window.confirm("Снять все переопределения состава?")
        )
          return;
        wait(true);
        try {
          await api(path, "PUT", rows);
          refresh();
        } catch (e) {
          report(e.message);
        } finally {
          wait(false);
        }
      }}
    >
      <p>
        Внутри группы должны выполняться все условия. Между группами действует
        «ИЛИ». Без группы компонент включается всегда.
      </p>
      {rows.map((row, i) => {
        const patch = (fn) => update((r) => fn(r[i]));
        return (
          <div className="recipe" key={i}>
            <div className="row">
              <h3>Позиция {i + 1}</h3>
              <Btn
                icon="delete"
                title="Убрать позицию"
                onClick={() => update((r) => r.splice(i, 1))}
              />
            </div>
            <div className="fields">
              <label>
                Родитель
                <Select
                  label="Родитель"
                  items={choices}
                  value={row.parent_product_id}
                  onChange={(v) =>
                    patch((x) => (x.parent_product_id = +v || null))
                  }
                />
              </label>
              <label>
                Компонент
                <Select
                  label="Компонент"
                  items={choices.filter(([v]) => v !== row.parent_product_id)}
                  value={row.material_id}
                  onChange={(v) => patch((x) => (x.material_id = +v || null))}
                />
              </label>
              <label>
                Источник расхода
                <select
                  value={row.amount_parameter_id || ""}
                  onChange={(e) =>
                    patch((x) => {
                      x.amount_parameter_id =
                        Number(e.target.value) || undefined;
                      if (x.amount_parameter_id && !(x.material_amount > 0))
                        x.material_amount = 1;
                    })
                  }
                >
                  <option value="">Фиксированная норма</option>
                  {(config.range_parameters || []).map(({ parameter }) => (
                    <option key={parameter.id} value={parameter.id}>
                      {parameterLabel(parameter.field_name)} · {parameter.unit}
                    </option>
                  ))}
                </select>
              </label>
              {!row.amount_parameter_id && (
                <label>
                  Расход на единицу
                  <input
                    type="number"
                    step=".001"
                    min=".001"
                    required
                    value={row.material_amount}
                    onChange={(e) =>
                      patch(
                        (x) =>
                          (x.material_amount =
                            e.target.value === "" ? "" : +e.target.value),
                      )
                    }
                  />
                </label>
              )}
              <label className="check">
                <input
                  type="checkbox"
                  checked={!!row.base}
                  onChange={(e) => patch((x) => (x.base = e.target.checked))}
                />
                Базовый компонент
              </label>
            </div>
            {row.groups.map((group, j) => (
              <div key={j}>
                <h4>{j ? "ИЛИ" : "Условия включения"}</h4>
                {group.predicates.map((pred, k) => (
                  <Rule
                    key={k}
                    rule={pred}
                    config={config}
                    change={(v) =>
                      patch((x) => (x.groups[j].predicates[k] = v))
                    }
                    remove={() =>
                      patch((x) => {
                        if (group.predicates.length === 1)
                          x.groups.splice(j, 1);
                        else x.groups[j].predicates.splice(k, 1);
                      })
                    }
                  />
                ))}
                <Btn
                  onClick={() => patch((x) => x.groups[j].predicates.push({}))}
                >
                  + И
                </Btn>
              </div>
            ))}
            <Btn
              onClick={() => patch((x) => x.groups.push({ predicates: [{}] }))}
            >
              {row.groups.length ? "+ ИЛИ" : "+ Добавить условие"}
            </Btn>
          </div>
        );
      })}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <div className="row">
        <Btn
          icon="plus"
          onClick={() =>
            set([
              ...rows,
              {
                parent_product_id: id,
                material_amount: 1,
                base: false,
                groups: [],
              },
            ])
          }
        >
          Позиция
        </Btn>
        <button disabled={busy} className="primary">
          Сохранить состав
        </button>
      </div>
    </form>
  );
}
export function Recipe({ product }) {
  const root = "products/" + product.id,
    path = root + "/bom-positions";
  const rows = useData(path),
    config = useData(root + "/config"),
    products = useData("products", true);
  return (
    <Load state={rows}>
      {(original) => (
        <Load state={config}>
          {(c) => (
            <Load state={products}>
              {(all) => (
                <Builder
                  original={original}
                  path={path}
                  products={all}
                  config={c}
                  id={product.id}
                />
              )}
            </Load>
          )}
        </Load>
      )}
    </Load>
  );
}
