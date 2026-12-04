-- +goose Up

-- Статус и срок исполнения заказа (OrderStatus в API)
ALTER TABLE orders
    ADD COLUMN status TEXT NOT NULL DEFAULT 'new',
    ADD COLUMN due_date DATE,
    ADD CONSTRAINT chk_order_status
        CHECK (status IN ('new', 'confirmed', 'in_progress', 'completed', 'cancelled'));

CREATE INDEX IF NOT EXISTS idx_orders_status
ON orders USING btree (status);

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

DROP INDEX IF EXISTS idx_orders_status;
ALTER TABLE orders
    DROP CONSTRAINT IF EXISTS chk_order_status,
    DROP COLUMN IF EXISTS due_date,
    DROP COLUMN IF EXISTS status;
