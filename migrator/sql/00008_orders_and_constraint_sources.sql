-- +goose Up

-- Номер заказа хранится и может быть изменён (PATCH /orders/{id}), поэтому он уникален.
-- Новые заказы получают номер ORD-<год>-<id>; существующие заполняются так же.
ALTER TABLE orders ADD COLUMN number TEXT;
UPDATE orders SET number = 'ORD-' || to_char(created_at, 'YYYY') || '-' || lpad(id::text, 4, '0');
ALTER TABLE orders
    ALTER COLUMN number SET NOT NULL,
    ADD CONSTRAINT uq_orders_number UNIQUE (number),
    ADD CONSTRAINT chk_order_number_not_blank CHECK (btrim(number) <> '');

-- Позиция заказа получает собственный идентификатор (item_id в API),
-- одно изделие по-прежнему встречается в заказе один раз
ALTER TABLE order_items DROP CONSTRAINT order_items_pkey;
ALTER TABLE order_items
    ADD COLUMN id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ADD CONSTRAINT uq_order_items_order_product UNIQUE (order_id, product_id);

-- Исходный текст правил и функций в том виде, как его ввёл технолог
ALTER TABLE template_constraints
    ADD COLUMN source JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD CONSTRAINT chk_template_constraint_source CHECK (jsonb_typeof(source) = 'object');
ALTER TABLE template_constraints ALTER COLUMN source DROP DEFAULT;

ALTER TABLE config_functions
    ADD COLUMN body_source TEXT NOT NULL DEFAULT '';
ALTER TABLE config_functions ALTER COLUMN body_source DROP DEFAULT;

-- Цена за единицу числового параметра называется так же, как в API (price_per_unit)
ALTER TABLE range_parameters RENAME COLUMN unit_price TO price_per_unit;
ALTER TABLE range_parameters RENAME CONSTRAINT chk_range_parameter_unit_price TO chk_range_parameter_price_per_unit;


-- +goose Down
ALTER TABLE range_parameters RENAME CONSTRAINT chk_range_parameter_price_per_unit TO chk_range_parameter_unit_price;
ALTER TABLE range_parameters RENAME COLUMN price_per_unit TO unit_price;

ALTER TABLE config_functions DROP COLUMN IF EXISTS body_source;
ALTER TABLE template_constraints
    DROP CONSTRAINT IF EXISTS chk_template_constraint_source,
    DROP COLUMN IF EXISTS source;

ALTER TABLE order_items
    DROP CONSTRAINT IF EXISTS uq_order_items_order_product,
    DROP COLUMN IF EXISTS id;
ALTER TABLE order_items ADD PRIMARY KEY (order_id, product_id);

ALTER TABLE orders
    DROP CONSTRAINT IF EXISTS chk_order_number_not_blank,
    DROP CONSTRAINT IF EXISTS uq_orders_number,
    DROP COLUMN IF EXISTS number;
