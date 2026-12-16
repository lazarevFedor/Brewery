import { parameterLabel, parameterValue } from "./parameter-labels";
import React, { useId, useState } from "react";
import { Load, useData } from "./ui";
import "./brewing.css";

const stepNotes = {
  Затирание:
    "Смешиваем дроблёный солод с тёплой водой, чтобы получить сладкое сусло.",
  Варка: "Кипятим сусло с хмелем, который придаёт пиву горечь и аромат.",
  Брожение:
    "Охлаждаем сусло и добавляем дрожжи. Во время брожения формируется вкус сорта.",
  Розлив: "Разливаем готовое пиво и герметично закрываем тару.",
};
const amount = (n, u) =>
  Number(n).toLocaleString("ru-RU", { maximumFractionDigits: 6 }) +
  " " +
  (u || "");
function Composition({ norms }) {
  return (
    <ul className="brew-list">
      {norms.map(({ material: m, total_amount: n }) => (
        <li key={m.id}>
          <span>{m.name}</span>
          <b>{amount(n, m.units)}</b>
        </li>
      ))}
    </ul>
  );
}
export function Brewing({ product: p, expanded = false }) {
  const [show, set] = useState(expanded);
  const id = useId();
  const variant = p.kind === "variant" && p.template_id;
  const recipe = useData(
    "products/" + (variant || p.id) + "/operations?quantity=1",
  );
  const spec = useData(
    variant ? "products/" + p.id + "/specification?quantity=1" : null,
  );
  return (
    <section className="brew">
      <Load state={recipe}>
        {(card) => {
          const steps = card.operations || [];
          function contents(norms) {
            const pack = norms.filter((x) =>
              /^(бутылк|банк[аи]|кег|крышк|этикетк)/i.test(x.material.name),
            );
            return (
              <>
                <h3>{p.kind === "template" ? "Базовый состав" : "Состав"}</h3>
                {norms.length ? (
                  <Composition norms={norms.filter((x) => !pack.includes(x))} />
                ) : (
                  <p>Состав пока не указан.</p>
                )}
                {pack.length > 0 && (
                  <>
                    <small>Упаковка</small>
                    <Composition norms={pack} />
                  </>
                )}
                {p.kind === "template" && (
                  <p>Итоговый состав зависит от выбранных параметров.</p>
                )}
              </>
            );
          }
          return (
            <>
              {variant ? (
                <Load state={spec}>
                  {(data) => contents(data.material_norms || [])}
                </Load>
              ) : (
                contents(card.material_norms || [])
              )}
              <button
                type="button"
                className="brew-toggle"
                aria-expanded={show}
                aria-controls={id}
                onClick={(e) => {
                  const btn = e.currentTarget;
                  set(!show);
                  if (!show)
                    requestAnimationFrame(() =>
                      btn.scrollIntoView({
                        block: "start",
                        behavior: "smooth",
                      }),
                    );
                }}
              >
                {show ? "Свернуть техкарту" : "Посмотреть, как готовится"}
                <span aria-hidden="true">{show ? "−" : "+"}</span>
              </button>
              <div id={id} hidden={!show}>
                <h3>Технологическая карта</h3>
                <small>
                  {variant ? "Этапы по шаблону · " : ""}
                  {card.product?.name || p.name} · на одну единицу
                </small>
                {!steps.length && <p>Этапы приготовления пока не указаны.</p>}
                <ol className="brew-steps">
                  {steps.map((s, i) => {
                    const input = s.materials?.input_material;
                    return (
                      <li key={s.id}>
                        <span>{String(i + 1).padStart(2, "0")}</span>
                        <div>
                          <strong>{s.name}</strong>
                          {(s.description || stepNotes[s.name]) && (
                            <p>{s.description || stepNotes[s.name]}</p>
                          )}
                          {input && (
                            <div>
                              {input.name} ·{" "}
                              {amount(s.materials.material_amount, input.units)}
                            </div>
                          )}
                          <small>
                            {[
                              s.equipment?.name,
                              s.equipment?.work_center,
                              s.profession?.name,
                            ]
                              .filter(Boolean)
                              .join(" · ")}
                          </small>
                          {Object.entries(s.parameters || {}).map(([k, v]) => (
                            <div key={k}>
                              {parameterLabel(k)} · {parameterValue(k, v)}
                            </div>
                          ))}
                        </div>
                      </li>
                    );
                  })}
                </ol>
              </div>
            </>
          );
        }}
      </Load>
    </section>
  );
}
