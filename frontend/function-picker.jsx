import React, { useState } from "react";
import { Btn, Fields, Submit, Load, useData, api } from "./ui";
import { parameterLabel } from "./parameter-labels";

const reference = (key) => "params[" + JSON.stringify(key) + "]";
function FunctionPicker({ product, onApply }) {
  const functions = useData("config/functions");
  const config = useData("products/" + product.id + "/config");
  const [code, setCode] = useState(""),
    [values, setValues] = useState({}),
    [error, setError] = useState("");
  return (
    <Load state={functions}>
      {(rows) => (
        <Load state={config}>
          {(c) => {
            const f = rows.find((x) => x.code === code);
            const parameters = [
              ...(c.range_parameters || []).map((x) => ({
                ...x.parameter,
                type: "number",
              })),
              ...(c.enum_parameters || []).map((x) => ({
                ...x.parameter,
                type: "enum",
                values: x.values,
              })),
              ...Object.entries(c.fixed_parameters || {}).map(
                ([field_name, value]) => ({
                  field_name,
                  type: typeof value === "number" ? "number" : "string",
                }),
              ),
            ];
            function patch(i, change) {
              setValues((v) => ({ ...v, [i]: { ...v[i], ...change } }));
              setError("");
            }
            const args = f?.arguments || [];
            return (
              <fieldset className="config-help">
                <legend>Выбрать готовую функцию</legend>
                <label>
                  Функция
                  <select
                    value={code}
                    onChange={(e) => {
                      setCode(e.target.value);
                      setValues({});
                      setError("");
                    }}
                  >
                    <option value="">Выберите функцию…</option>
                    {rows
                      .filter((x) => x.result_type === "boolean")
                      .map((x) => (
                        <option key={x.code} value={x.code}>
                          {x.code}({x.arguments.map((a) => a.name).join(", ")})
                        </option>
                      ))}
                  </select>
                </label>
                <p>
                  Здесь показаны функции, возвращающие результат проверки «да /
                  нет».
                </p>
                {f && (
                  <>
                    <code>{f.body}</code>
                    {args.map((a, i) => {
                      const v = values[i] || {},
                        mode = v.mode || "parameter";
                      const available = parameters.filter(
                        (p) =>
                          (a.type !== "enum" && p.type === a.type) ||
                          (a.type === "enum" &&
                            p.type === "enum" &&
                            p.id === a.enum_parameter_id),
                      );
                      const enumValues =
                        (c.enum_parameters || []).find(
                          (x) => x.parameter.id === a.enum_parameter_id,
                        )?.values || [];
                      return (
                        <div className="function-argument" key={code + i}>
                          <label>
                            Аргумент {a.name}
                            <select
                              aria-label={"Источник " + a.name}
                              value={mode}
                              onChange={(e) =>
                                patch(i, { mode: e.target.value, value: "" })
                              }
                            >
                              <option value="parameter">Параметр товара</option>
                              <option value="constant">
                                Постоянное значение
                              </option>
                            </select>
                          </label>
                          {mode === "parameter" ? (
                            <label>
                              Параметр
                              <select
                                aria-label={"Значение " + a.name}
                                value={v.value || ""}
                                onChange={(e) =>
                                  patch(i, { value: e.target.value })
                                }
                              >
                                <option value="">Выберите…</option>
                                {available.map((p) => (
                                  <option
                                    key={p.field_name}
                                    value={p.field_name}
                                  >
                                    {parameterLabel(p.field_name)}
                                  </option>
                                ))}
                              </select>
                              {!available.length && (
                                <small>Нет параметров подходящего типа.</small>
                              )}
                            </label>
                          ) : (
                            <label>
                              Значение
                              {a.type === "boolean" ? (
                                <select
                                  aria-label={"Значение " + a.name}
                                  value={v.value ?? ""}
                                  onChange={(e) =>
                                    patch(i, { value: e.target.value })
                                  }
                                >
                                  <option value="">Выберите…</option>
                                  <option value="true">Да</option>
                                  <option value="false">Нет</option>
                                </select>
                              ) : a.type === "enum" ? (
                                <select
                                  aria-label={"Значение " + a.name}
                                  value={v.value ?? ""}
                                  onChange={(e) =>
                                    patch(i, { value: e.target.value })
                                  }
                                >
                                  <option value="">Выберите…</option>
                                  {enumValues.map((x) => (
                                    <option
                                      key={x.id}
                                      value={JSON.stringify(x.value)}
                                    >
                                      {String(x.value)}
                                    </option>
                                  ))}
                                </select>
                              ) : (
                                <input
                                  aria-label={"Значение " + a.name}
                                  type={a.type === "number" ? "number" : "text"}
                                  step="any"
                                  value={v.value ?? ""}
                                  onChange={(e) =>
                                    patch(i, { value: e.target.value })
                                  }
                                />
                              )}
                            </label>
                          )}
                        </div>
                      );
                    })}
                    {error && (
                      <p className="error" role="alert">
                        {error}
                      </p>
                    )}
                    <Btn
                      onClick={() => {
                        try {
                          const expressions = args.map((a, i) => {
                            const v = values[i] || {};
                            if (v.value === undefined || v.value === "")
                              throw Error("Заполните аргумент " + a.name);
                            if ((v.mode || "parameter") === "parameter")
                              return reference(v.value);
                            if (a.type === "number") {
                              if (!Number.isFinite(Number(v.value)))
                                throw Error("Введите число для " + a.name);
                              return String(Number(v.value));
                            }
                            if (a.type === "boolean" || a.type === "enum")
                              return v.value;
                            return JSON.stringify(v.value);
                          });
                          onApply(f.code + "(" + expressions.join(", ") + ")");
                        } catch (e) {
                          setError(e.message);
                        }
                      }}
                    >
                      Подставить функцию в проверку
                    </Btn>
                  </>
                )}
              </fieldset>
            );
          }}
        </Load>
      )}
    </Load>
  );
}
export function ConstraintEditor({ product, code = "", rule = {} }) {
  const [expression, setExpression] = useState(rule.assert || "");
  return (
    <Submit
      save={(fd) => {
        const value = {
          kind: "expr",
          assert: expression,
          message: fd.get("message"),
          ...(fd.get("when") ? { when: fd.get("when") } : {}),
        };
        return api("products/" + product.id, "PATCH", {
          constraints: { [code || fd.get("code")]: value },
        });
      }}
    >
      <Fields
        fields={[
          !code && ["code", "Код правила", "text", "", true],
          ["when", "Условие применения (необязательно)", "text", rule.when],
        ]}
      />
      <FunctionPicker product={product} onApply={setExpression} />
      <label>
        Проверка *
        <textarea
          name="assert"
          required
          rows={3}
          value={expression}
          onChange={(e) => setExpression(e.target.value)}
          placeholder="Выберите функцию выше или введите выражение"
        />
      </label>
      <p>
        Кнопка подставляет вызов целиком. Выражение можно дополнить вручную
        перед сохранением.
      </p>
      <Fields
        fields={[
          [
            "message",
            "Сообщение покупателю при нарушении",
            "memo",
            rule.message,
            true,
          ],
        ]}
      />
    </Submit>
  );
}
