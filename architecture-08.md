# Задание № 8. Спецификация изделия для варианта исполнения

## 1. Общая идея

Технолог один раз описывает базовый рецепт пива и задаёт условия для отдельных ингредиентов. Например, в рецепте сезонного эля апельсиновая цедра входит в состав варки, если выбраны пшеничная основа и цитрусовая добавка. При добавлении шаблона в заказ Brewery уже проверяет допустимость выбранной комбинации и сохраняет вариант исполнения. Для задания № 8 предлагается по ID этого варианта формировать два результата за один запрос — дерево фактически выбранных компонентов и сводные нормы расхода конечных материалов.

Расчёт начинается с шаблона, указанного в `variant.template_id`, и повторяется на каждом уровне сборки.

1. Взять обычный состав родителя из `materials`. Если у шаблона есть свои позиции для пары «родитель + компонент», они заменяют обычную строку для этой пары. Через такие позиции можно также добавить компонент, отсутствующий в обычном составе.
2. Включить каждую позицию, у которой условие отсутствует или истинно для сохранённых параметров корневого варианта. Если все условия для компонента ложны, исключить эту ветвь целиком.
3. Раскрыть включённые сборки до конечных материалов. В дереве показать количество на единицу родителя. Для сводной нормы перемножить количества вдоль каждого пути и сложить расход одного материала по всем путям. Например, на варку идут две порции хмелевой смеси. В каждой по 30 г хмеля Cascade, а ещё 10 г того же хмеля вносят отдельно. Сводная норма Cascade на варку составляет 2 × 30 + 10 = 70 г.

Спецификация рассчитывается при чтении по **текущему составу и правилам шаблона**. После правки рецепта технологом повторный запрос для ранее созданного варианта может вернуть другой состав.

## 2. Сущности Go

Ниже — предлагаемые типы пакета `internal/entities`. Расчёт использует существующие поля `Product.TemplateID` и `Product.Parameters` для выбора рецепта и чтения значений варианта.

**Изменение существующего типа.** В `MaterialProduct` предлагается добавить одно поле `TotalAmount` для расчёта спецификации. Встроенный `Material` уже хранит `ProductID`, `MaterialID`, норму `MaterialAmount` на единицу родителя и признак `Base`.

```go
type MaterialProduct struct {
	Material
	Product

	Materials   []MaterialProduct
	TotalAmount float64 // Расход по этому пути на запрошенное количество изделий.
}
```

Например, при норме 30 г Cascade на порцию смеси и двух порциях на варку у узла хмеля `MaterialAmount` равен 30, а `TotalAmount` для одной варки равен 60. В сводную норму войдут также 10 г отдельного внесения. HTTP-обработчик возвращает прежние поля узла дерева, а накопленные количества использует для свода.

**Новые типы.** Позиция шаблона связывает строку состава с условиями её включения. Например, для одной хмелевой смеси можно задать две позиции — одну порцию при умеренном охмелении и две при интенсивном.

```go
type TemplateBOMPosition struct {
	Material // ProductID — родительская сборка, MaterialID — компонент.
	ID         int64
	TemplateID int64
	Groups     []BOMConjunction
}

type BOMConjunction struct {
	Predicates []BOMPredicate
}

type BOMPredicate struct {
	Operator string
	Operand  ParameterValue
}

type VariantSpecification struct {
	Tree          []MaterialProduct
	MaterialNorms []MaterialProduct
}
```

- `TemplateBOMPosition` принадлежит одному шаблону. Пустой список групп означает безусловное включение позиции.
- `BOMConjunction` объединяет предикаты через И, а позиция объединяет группы через ИЛИ. В СДНФ каждая группа охватывает все параметры данной функции.
- `BOMPredicate` задаёт одно сравнение. Существующий `ParameterValue` хранит пару `RangeParameterID` и `NumericValue` либо пару `EnumParameterID` и `EnumValueID`. Например, предикат может проверять равенство параметра «Основа» значению «Пшеничная».
- `VariantSpecification` объединяет дерево и сгруппированные конечные материалы. Для HTTP-ответа используются существующие схемы `MaterialTreeNode` и `MaterialNorm`.

## 3. Изменения в PostgreSQL

Предлагаемый фрагмент миграции Goose для двух новых таблиц. Номера группы и предиката соответствуют порядку элементов в `Groups` и `Predicates`.

```sql
-- +goose Up
CREATE TABLE template_bom_positions (
    id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    template_id       BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    parent_product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    material_id       BIGINT NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    material_amount   NUMERIC(10,3) NOT NULL CHECK (material_amount > 0),
    base              BOOLEAN NOT NULL DEFAULT FALSE,
    CHECK (parent_product_id <> material_id)
);

CREATE INDEX idx_template_bom_positions_parent
    ON template_bom_positions (template_id, parent_product_id, material_id);

CREATE TABLE bom_position_predicates (
    position_id        BIGINT NOT NULL REFERENCES template_bom_positions(id) ON DELETE CASCADE,
    group_no           INTEGER NOT NULL CHECK (group_no > 0),
    predicate_no       INTEGER NOT NULL CHECK (predicate_no > 0),
    operator           TEXT NOT NULL,
    range_parameter_id BIGINT REFERENCES range_parameters(id) ON DELETE RESTRICT,
    numeric_value      NUMERIC(8,3),
    enum_parameter_id  BIGINT REFERENCES enum_parameters(id) ON DELETE RESTRICT,
    enum_value_id      BIGINT,
    PRIMARY KEY (position_id, group_no, predicate_no),
    FOREIGN KEY (enum_value_id, enum_parameter_id)
        REFERENCES parameter_values(id, enum_parameter_id) ON DELETE RESTRICT,
    CHECK (
        (range_parameter_id IS NOT NULL AND numeric_value IS NOT NULL
         AND enum_parameter_id IS NULL AND enum_value_id IS NULL
         AND operator IN ('=', '<>', '<', '<=', '>', '>='))
        OR
        (enum_parameter_id IS NOT NULL AND enum_value_id IS NOT NULL
         AND range_parameter_id IS NULL AND numeric_value IS NULL
         AND operator IN ('=', '<>'))
    )
);

-- +goose Down
DROP TABLE bom_position_predicates;
DROP TABLE template_bom_positions;
```

При записи сервис проверяет, что `template_id` указывает на шаблон, параметры доступны этому шаблону, а состав с новыми позициями не содержит циклов. Для расчёта планируется хранимая функция PostgreSQL. Она раскрывает связи из `materials` с учётом правил и значений из `products_parameters`, возвращая каждое включённое вхождение с количеством по его пути.

## 4. Изменения в HTTP API

| Новый запрос | Доступ | Назначение |
|---|---|---|
| `GET /api/products/{template_id}/bom-positions` | `bearerAuth` | Получить позиции шаблона с количествами и группами условий для редактирования. |
| `PUT /api/products/{template_id}/bom-positions` | `bearerAuth` | Заменить весь набор позиций шаблона в одной транзакции. Проверяются компоненты, количества, параметры, значения и отсутствие циклов. Пустой список снимает все переопределения шаблона. |
| `GET /api/products/{variant_id}/specification?quantity=1` | Публичный | Получить `tree` с составом варианта и `material_norms` со сводными нормами на запрошенное количество изделий. По умолчанию расчёт выполняется на одно изделие. |

Изменений в контрактах существующих запросов не требуется. `POST /api/orders/{id}/items` уже возвращает позицию заказа с ID созданного варианта в `product.id`. По этому ID клиент запрашивает спецификацию. Маршруты `/materials` и `/materials/norms` продолжают обслуживать обычный состав по действующим правилам. [Действующая спецификация API](api/services.openapi.json)

### Пример правила включения в состав

Для сезонного эля технолог задаёт правило. Две порции хмелевой смеси входят в одну варку, если объём варки равен **250 л и основа пшеничная**, или если объём равен **300 л и основа ячменная**. Например, при 250 л и ячменной основе смесь исключается. Ещё 10 г хмеля Cascade вносят напрямую в каждую варку, независимо от объёма и основы.

Поле `groups` содержит альтернативные наборы условий для одной позиции. Внутри группы все сравнения из `predicates` должны выполниться (**И**). Между группами достаточно одной выполненной группы (**ИЛИ**). У прямого внесения Cascade поле `groups` равно `[]`, поэтому эта позиция включается всегда.

В примере `7` — ID шаблона эля и родительской сборки для обеих позиций верхнего уровня. `17` и `83` — ID хмелевой смеси и хмеля Cascade. Числовой параметр «Объём варки» имеет ID `31`, параметр-перечисление «Основа» — ID `12`. В его справочнике `51` означает «Пшеничная», а `52` — «Ячменная».

Технолог отправляет `PUT /api/products/7/bom-positions` с токеном и следующим JSON. Тело запроса содержит весь набор позиций шаблона, поскольку `PUT` заменяет его целиком.

```json
[
  {
    "parent_product_id": 7,
    "material_id": 17,
    "material_amount": 2,
    "base": false,
    "groups": [
      {
        "predicates": [
          { "operator": "=", "range_parameter_id": 31, "numeric_value": 250 },
          { "operator": "=", "enum_parameter_id": 12, "enum_value_id": 51 }
        ]
      },
      {
        "predicates": [
          { "operator": "=", "range_parameter_id": 31, "numeric_value": 300 },
          { "operator": "=", "enum_parameter_id": 12, "enum_value_id": 52 }
        ]
      }
    ]
  },
  {
    "parent_product_id": 7,
    "material_id": 83,
    "material_amount": 10,
    "base": false,
    "groups": []
  }
]
```
