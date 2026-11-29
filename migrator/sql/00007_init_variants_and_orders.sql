-- +goose Up

-- Вид изделия: простое, типовое (шаблон) или вариант исполнения
ALTER TABLE products
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'simple',
    ADD COLUMN template_id BIGINT REFERENCES products (id) ON DELETE RESTRICT,
    ADD CONSTRAINT chk_product_kind CHECK (kind IN ('simple', 'template', 'variant')),
    ADD CONSTRAINT chk_product_variant_template CHECK ((kind = 'variant') = (template_id IS NOT NULL)),
    ADD CONSTRAINT chk_product_not_own_template CHECK (template_id IS DISTINCT FROM id);

CREATE INDEX IF NOT EXISTS idx_products_template_id
ON products USING btree (template_id);

-- Цена параметров: за единицу числового параметра и за значение перечисления
ALTER TABLE range_parameters
    ADD COLUMN unit_price NUMERIC(12, 2) NOT NULL DEFAULT 0,
    ADD CONSTRAINT chk_range_parameter_unit_price CHECK (unit_price >= 0);

ALTER TABLE parameter_values
    ADD COLUMN price NUMERIC(12, 2) NOT NULL DEFAULT 0,
    ADD CONSTRAINT chk_parameter_value_price CHECK (price >= 0);

-- Параметры шаблона, значения которых выбирает пользователь
CREATE TABLE IF NOT EXISTS template_configurable_parameters (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    template_id BIGINT NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    range_parameter_id BIGINT REFERENCES range_parameters (id) ON DELETE RESTRICT,
    enum_parameter_id BIGINT REFERENCES enum_parameters (id) ON DELETE RESTRICT,
    required BOOLEAN NOT NULL,
    CONSTRAINT chk_template_configurable_parameter_kind
        CHECK (num_nonnulls(range_parameter_id, enum_parameter_id) = 1),
    CONSTRAINT uq_template_configurable_range UNIQUE (template_id, range_parameter_id),
    CONSTRAINT uq_template_configurable_enum UNIQUE (template_id, enum_parameter_id)
);

-- Библиотека функций для ограничений на значения параметров
CREATE TABLE IF NOT EXISTS config_functions (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    arguments JSONB NOT NULL,
    result_type TEXT NOT NULL,
    body JSONB NOT NULL,
    CONSTRAINT chk_config_function_arguments CHECK (jsonb_typeof(arguments) = 'array'),
    CONSTRAINT chk_config_function_result_type CHECK (result_type IN ('number', 'string', 'boolean', 'enum')),
    CONSTRAINT chk_config_function_code CHECK (
        btrim(code) <> ''
        AND code NOT IN ('if', 'is_set', 'not', 'and', 'or', 'in', 'eq', 'ne',
                         'add', 'sub', 'mul', 'div', 'lt', 'le', 'gt', 'ge')
    )
);

-- Ограничения на значения параметров у шаблона
CREATE TABLE IF NOT EXISTS template_constraints (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    template_id BIGINT NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    code TEXT NOT NULL,
    message TEXT NOT NULL,
    definition JSONB NOT NULL,
    CONSTRAINT chk_template_constraint_kind CHECK ((definition->>'kind' IN ('expression', 'table')) IS TRUE),
    CONSTRAINT uq_template_constraint_code UNIQUE (template_id, code)
);

-- Заказчики и заказы
CREATE TABLE IF NOT EXISTS customers (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL,
    contact TEXT,
    CONSTRAINT chk_customer_name_not_empty CHECK (btrim(name) <> '')
);

CREATE TABLE IF NOT EXISTS orders (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    customer_id BIGINT NOT NULL REFERENCES customers (id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    comment TEXT
);

CREATE INDEX IF NOT EXISTS idx_orders_customer_id
ON orders USING btree (customer_id);

CREATE TABLE IF NOT EXISTS order_items (
    order_id BIGINT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products (id) ON DELETE RESTRICT,
    quantity NUMERIC(10, 3) NOT NULL,
    unit_price NUMERIC(12, 2),
    PRIMARY KEY (order_id, product_id),
    CONSTRAINT chk_order_item_quantity_positive CHECK (quantity > 0),
    CONSTRAINT chk_order_item_unit_price CHECK (unit_price >= 0)
);

CREATE INDEX IF NOT EXISTS idx_order_items_product_id
ON order_items USING btree (product_id);

-- В заказ попадает только финальное изделие: простое или вариант исполнения (не шаблон)
-- +goose StatementBegin
CREATE FUNCTION fn_order_items_check_product()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM products
        WHERE id = NEW.product_id
          AND kind IN ('simple', 'variant')
          AND is_final_product
    ) THEN
        RAISE EXCEPTION 'Изделие % нельзя добавить в заказ: нужно финальное изделие (simple или variant)', NEW.product_id
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_order_items_check_product
BEFORE INSERT OR UPDATE OF product_id ON order_items
FOR EACH ROW
EXECUTE FUNCTION fn_order_items_check_product();


-- +goose Down
DROP TRIGGER IF EXISTS trg_order_items_check_product ON order_items;
DROP FUNCTION IF EXISTS fn_order_items_check_product();
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS customers;
DROP TABLE IF EXISTS template_constraints;
DROP TABLE IF EXISTS config_functions;
DROP TABLE IF EXISTS template_configurable_parameters;
ALTER TABLE parameter_values
    DROP CONSTRAINT IF EXISTS chk_parameter_value_price,
    DROP COLUMN IF EXISTS price;
ALTER TABLE range_parameters
    DROP CONSTRAINT IF EXISTS chk_range_parameter_unit_price,
    DROP COLUMN IF EXISTS unit_price;
DROP INDEX IF EXISTS idx_products_template_id;
ALTER TABLE products
    DROP CONSTRAINT IF EXISTS chk_product_not_own_template,
    DROP CONSTRAINT IF EXISTS chk_product_variant_template,
    DROP CONSTRAINT IF EXISTS chk_product_kind,
    DROP COLUMN IF EXISTS template_id,
    DROP COLUMN IF EXISTS kind;
