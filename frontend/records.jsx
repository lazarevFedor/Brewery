import React from "react";
import { Link } from "react-router-dom";
import { Btn, Load, useData, Pairs, Table, useApp, date } from "./ui";
function ClassRelations({ id, parent }) {
  const p = useData(parent ? "classes/parent/" + id : null);
  const children = useData("classes/children/" + id);
  const { open, close } = useApp();
  const show = (x) => open(x.name, <RecordDetails path={"classes/" + x.id} />);
  return (
    <>
      <h3>Иерархия</h3>
      {parent ? (
        <Load state={p}>
          {(x) => (
            <p>
              Родитель · <Btn onClick={() => show(x)}>{x.name}</Btn>
            </p>
          )}
        </Load>
      ) : (
        <p>Корневой класс</p>
      )}
      <Load state={children}>
        {(xs) => (
          <div className="record-links">
            {xs.length ? (
              xs.map((x) => (
                <Btn key={x.id} onClick={() => show(x)}>
                  {x.name}
                </Btn>
              ))
            ) : (
              <span>Дочерних классов нет.</span>
            )}
          </div>
        )}
      </Load>
      <Link onClick={close} to={"/products?class=" + id}>
        Изделия этого класса
      </Link>
    </>
  );
}
export function RecordDetails({ path }) {
  const state = useData(path);
  const { close } = useApp();
  return (
    <Load state={state}>
      {(x) => (
        <div>
          <Pairs
            data={Object.fromEntries(
              Object.entries({
                Номер: x.id,
                Название: x.name,
                Описание: x.description,
                Контакт: x.contact,
                "Рабочий центр": x.work_center,
                Шаг: x.step_number,
                "Трудоёмкость, чел.-ч": x.labor_cost,
                Класс: x.operation_class?.name,
                Профессия: x.profession?.name,
                Оборудование: x.equipment?.name,
                Дата: x.created_at ? date(x.created_at) : undefined,
                Изменение: x.changes,
              }).filter(([, v]) => v !== undefined && v !== null && v !== ""),
            )}
          />
          {x.parameters && (
            <>
              <h3>Параметры</h3>
              <Pairs data={x.parameters} />
            </>
          )}
          {x.materials && (
            <Pairs
              data={{
                Компонент: x.materials.input_material?.name,
                Изделие: (
                  <Link
                    onClick={close}
                    to={"/products/" + x.materials.output_product?.id}
                  >
                    {x.materials.output_product?.name}
                  </Link>
                ),
                "Норма расхода": x.materials.material_amount,
              }}
            />
          )}
          {(x.range_parameters || x.enum_parameters) && (
            <>
              <h3>Параметры класса</h3>
              <Table
                heads={["Имя", "Тип", "Значения"]}
                rows={[
                  ...(x.range_parameters || []).map((p) => [
                    p.field_name,
                    "Число",
                    p.min_val + "…" + p.max_val + " " + p.unit,
                  ]),
                  ...(x.enum_parameters || []).map((p) => [
                    p.field_name,
                    "Перечисление",
                    p.enum_type,
                  ]),
                ]}
              />
            </>
          )}
          {path.startsWith("classes/") && (
            <ClassRelations key={x.id} id={x.id} parent={x.parent} />
          )}
          {path.startsWith("customers/") && (
            <Link onClick={close} to={"/orders?customer_id=" + x.id}>
              Заказы клиента
            </Link>
          )}
        </div>
      )}
    </Load>
  );
}
