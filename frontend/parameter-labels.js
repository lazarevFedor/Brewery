// Presentation only. API field names remain unchanged.
const parameters = {
  fruit_profile: ["Вид пюре"],
  fruit_puree_g: ["Количество пюре", "г"],
  hop_profile: ["Профиль хмеля"],
  hop_dose: ["Дозировка хмеля", "г"],
  dry_hops_g: ["Сухое охмеление", "г"],
  second_hop_addition_g: ["Вторая порция хмеля", "г"],
  roast_level: ["Обжарка солода"],
  batch_volume_l: ["Объём партии", "л"],
  abv: ["Крепость", "%"],
  ibu: ["Горечь", "IBU"],
  aroma: ["Аромат"],
  hour_salary: ["Стоимость часа работы", "₽/ч"],
};
export function parameterLabel(key) {
  return (
    parameters[key]?.[0] ||
    String(key)
      .replace(/[_-]+/g, " ")
      .replace(/^./u, (c) => c.toLocaleUpperCase("ru-RU"))
  );
}
export function unitLabel(unit) {
  return (
    { g: "г", kg: "кг", l: "л", L: "л", ml: "мл", h: "ч", min: "мин" }[unit] ||
    unit ||
    ""
  );
}
export function parameterValue(key, value) {
  if (value == null) return "—";
  if (typeof value === "number") {
    const unit = parameters[key]?.[1];
    return (
      value.toLocaleString("ru-RU", { maximumFractionDigits: 6 }) +
      (unit ? " " + unit : "")
    );
  }
  if (typeof value === "boolean") return value ? "Да" : "Нет";
  if (typeof value === "object")
    return String(
      value.value_raw ?? value.value ?? value.name ?? JSON.stringify(value),
    );
  return String(value);
}
export function parameterPairs(values = {}) {
  return Object.fromEntries(
    Object.entries(values || {}).map(([key, value]) => [
      parameterLabel(key),
      parameterValue(key, value),
    ]),
  );
}
