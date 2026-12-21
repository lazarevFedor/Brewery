import React, {
  createContext,
  useContext,
  useEffect,
  useState,
  useRef,
} from "react";
import { I } from "./art";
export const AppContext = createContext();
export const useApp = () => useContext(AppContext);
export const money = (x) =>
  x == null
    ? "—"
    : Number(x).toLocaleString("ru-RU", { maximumFractionDigits: 2 }) + " ₽";
export const date = (x) => (x ? new Date(x).toLocaleDateString("ru-RU") : "—");
export const kinds = {
  simple: "Обычное",
  template: "Шаблон",
  variant: "Вариант",
};
export const options = (items, label = (x) => x.name) =>
  items.map((x) => [x.id, label(x) + " · #" + x.id]);
export const enc = encodeURIComponent;
export async function api(path, method = "GET", data, signal) {
  const token = sessionStorage.getItem("brewery");
  const r = await fetch("/api/" + path, {
    method,
    signal,
    headers: {
      ...(token && { Authorization: "Bearer " + token }),
      ...(data !== undefined && { "Content-Type": "application/json" }),
    },
    body: JSON.stringify(data),
  }).catch((e) => {
    if (e.name === "AbortError") throw e;
    throw Error("Не удалось подключиться к API пивоварни.");
  });
  const raw = await r.text();
  let v;
  try {
    v = JSON.parse(raw);
  } catch {}
  if (!r.ok) {
    if (
      r.status === 401 &&
      path !== "login" &&
      token === sessionStorage.getItem("brewery")
    )
      window.dispatchEvent(new Event("expired"));
    throw Error(
      [
        path === "login" && [401, 403].includes(r.status)
          ? "Проверьте логин и пароль"
          : v?.message ||
            (r.status >= 500
              ? "Нет ответа от сервера Brewery. Проверьте запуск API."
              : "Ошибка " + r.status),
        ...(v?.violations || v?.details?.violations || []).map(
          (x) => x.message || x.code,
        ),
      ]
        .filter(Boolean)
        .join(" · "),
    );
  }
  if (raw && v === undefined) throw Error("Сервер вернул неожиданный ответ");
  return v;
}
export async function list(path, signal) {
  let out = [];
  for (let offset = 0; ; offset += 100) {
    const rows =
      (await api(
        path + (path.includes("?") ? "&" : "?") + "limit=100&offset=" + offset,
        "GET",
        undefined,
        signal,
      )) || [];
    if (!Array.isArray(rows)) throw Error("Ожидался список");
    if (
      offset &&
      rows.length &&
      JSON.stringify(out.slice(-100)) === JSON.stringify(rows)
    )
      return out;
    out.push(...rows);
    if (rows.length < 100) return out;
  }
}
export function useData(path, paged = false) {
  const { rev } = useApp();
  const [state, set] = useState({});
  useEffect(() => {
    if (!path) return;
    const c = new AbortController();
    set((prev) =>
      prev.path === path && prev.data !== undefined ? prev : { path },
    );
    const request = paged
      ? list(path, c.signal)
      : api(path, "GET", undefined, c.signal);
    request
      .then((data) => {
        if (!c.signal.aborted) set({ path, data: data ?? [] });
      })
      .catch((e) => {
        if (!c.signal.aborted) set({ path, error: e.message });
      });
    return () => c.abort();
  }, [path, rev, paged]);
  return state.path === path ? state : {};
}
export function Load({ state, children }) {
  const { refresh } = useApp();
  if (state.error)
    return (
      <div className="empty error" role="alert">
        {state.error}{" "}
        <button onClick={refresh} type="button">
          Повторить
        </button>
      </div>
    );
  return state.data === undefined ? (
    <div className="empty">Загрузка…</div>
  ) : (
    children(state.data)
  );
}
export function Btn({ icon, children, ...props }) {
  return (
    <button type="button" {...props}>
      {icon && <I n={icon} s={17} />}
      {children}
    </button>
  );
}
export function Heading({ title, children }) {
  return (
    <div className="row heading">
      <h1>{title}</h1>
      <div className="tools">{children}</div>
    </div>
  );
}
export function Table({ heads, rows, empty = "Записей пока нет" }) {
  return rows.length ? (
    <div className="scroll">
      <table>
        <thead>
          <tr>
            {heads.map((h, i) => (
              <th key={i}>{h}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={i}>
              {r.map((x, j) => (
                <td key={j}>{x ?? "—"}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  ) : (
    <div className="empty">{empty}</div>
  );
}
export function Pairs({ data }) {
  return (
    <dl>
      {Object.entries(data || {}).map(([k, v]) => (
        <div key={k}>
          <dt>{k}</dt>
          <dd>{v ?? "—"}</dd>
        </div>
      ))}
    </dl>
  );
}
export function Dialog({ title, children }) {
  const ref = useRef();
  const { close } = useApp();
  useEffect(() => {
    ref.current.showModal();
  }, []);
  return (
    <dialog ref={ref} onCancel={close} aria-label={title}>
      <div className="row">
        <h2>{title}</h2>
        <Btn icon="close" aria-label="Закрыть" onClick={close} />
      </div>
      {children}
    </dialog>
  );
}
export function Submit({
  save,
  label = "Сохранить",
  children,
  danger = false,
}) {
  const { done, close } = useApp();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        if (busy) return;
        setBusy(true);
        setError("");
        try {
          await save(new FormData(e.currentTarget));
          done();
        } catch (err) {
          setBusy(false);
          setError(err.message);
        }
      }}
    >
      {children}
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
      <footer>
        <Btn disabled={busy} onClick={close}>
          Отмена
        </Btn>
        <button className={danger ? "danger" : "primary"} disabled={busy}>
          {busy ? "Подождите…" : label}
        </button>
      </footer>
    </form>
  );
}
// Поле: ключ, подпись, тип или варианты, исходное значение, обязательность
export function Fields({ fields }) {
  return (
    <div className="fields">
      {fields
        .filter(Boolean)
        .map(([key, title, type = "text", v, required = false, attrs = {}]) => {
          const props = {
            name: key,
            required,
            defaultValue: v ?? "",
            ...attrs,
          };
          if (type === "bool")
            return (
              <label key={key} className="check">
                <input type="checkbox" name={key} defaultChecked={v} />
                {title}
              </label>
            );
          return (
            <label key={attrs["data-source"] || key}>
              {title}
              {required ? " *" : ""}
              {Array.isArray(type) ? (
                <select {...props}>
                  <option value="">Выберите…</option>
                  {type.map(([id, name]) => (
                    <option key={id} value={id}>
                      {name}
                    </option>
                  ))}
                </select>
              ) : type === "json" || type === "memo" ? (
                <textarea
                  {...props}
                  rows={type === "json" ? 4 : 2}
                  defaultValue={
                    type === "json" && v != null
                      ? JSON.stringify(v, null, 2)
                      : (v ?? "")
                  }
                />
              ) : (
                <input
                  type={type}
                  step={type === "number" ? "any" : undefined}
                  {...props}
                />
              )}
            </label>
          );
        })}
    </div>
  );
}
export function read(fd, fields, patch = false) {
  const body = {};
  for (const [key, , type, v] of fields.filter(Boolean)) {
    const raw = fd.get(key);
    if (type === "bool") body[key] = !!raw;
    else if (raw == null || raw === "") {
      if (patch && v != null && v !== "")
        body[key] = type === "text" || type === "memo" || !type ? "" : null;
    } else if (type === "json") {
      try {
        body[key] = JSON.parse(raw);
      } catch {
        throw Error("Проверьте формат JSON в поле " + key);
      }
    } else if (
      type === "number" ||
      (Array.isArray(type) && typeof type[0]?.[0] === "number")
    )
      body[key] = Number(raw);
    else body[key] = type === "password" ? raw : raw.trim();
    if (patch && JSON.stringify(body[key]) === JSON.stringify(v))
      delete body[key];
  }
  return body;
}
export function useActions() {
  const { open } = useApp();
  function edit(
    title,
    fields,
    path,
    method = "POST",
    transform = (x) => x,
    after,
  ) {
    open(
      title,
      <Submit
        save={async (fd) => {
          const body = transform(read(fd, fields, method === "PATCH"));
          if (method === "PATCH" && body && Object.keys(body).length === 0)
            throw Error("Нет изменений");
          const result = await api(
            typeof path === "function" ? path(body) : path,
            method,
            body,
          );
          after?.(result);
        }}
      >
        <Fields fields={fields} />
      </Submit>,
    );
  }
  function confirm(title, message, path, method = "DELETE", after) {
    open(
      title,
      <Submit
        label={method === "DELETE" ? "Удалить" : "Подтвердить"}
        danger={method === "DELETE"}
        save={async () => {
          await api(path, method);
          after?.();
        }}
      >
        <p>{message}</p>
      </Submit>,
    );
  }
  return { edit, confirm };
}
export function Actions({ edit, remove, children }) {
  return (
    <div className="tools">
      {children}
      {edit && (
        <Btn
          icon="edit"
          title="Изменить"
          aria-label="Изменить"
          onClick={edit}
        />
      )}
      {remove && (
        <Btn
          icon="delete"
          title="Удалить"
          aria-label="Удалить"
          onClick={remove}
        />
      )}
    </div>
  );
}
export function Search({ value, set, placeholder = "Поиск по названию" }) {
  return (
    <div className="search">
      <I n="search" />
      <input
        type="search"
        placeholder={placeholder}
        value={value}
        onChange={(e) => set(e.target.value)}
      />
    </div>
  );
}
