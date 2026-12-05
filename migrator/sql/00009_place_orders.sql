-- +goose Up
-- Оформление заказа: пока ordered_at пуст, заказ — черновик и его стоимость считается
-- по позициям при каждом чтении. При оформлении стоимость записывается в total_price,
-- после этого заказ и его позиции менять нельзя.
ALTER TABLE orders
    ADD COLUMN ordered_at TIMESTAMPTZ,
    ADD COLUMN total_price NUMERIC(14, 2),
    ADD CONSTRAINT chk_order_placed_total CHECK ((ordered_at IS NULL) = (total_price IS NULL)),
    ADD CONSTRAINT chk_order_total_price CHECK (total_price >= 0);

-- Оформленный заказ нельзя изменить или удалить. Код ошибки BR001 приложение
-- переводит в 409 Conflict.
-- +goose StatementBegin
CREATE FUNCTION fn_orders_forbid_placed_changes()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.ordered_at IS NOT NULL THEN
        RAISE EXCEPTION 'order % is placed and cannot be changed', OLD.id
            USING ERRCODE = 'BR001';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_orders_forbid_placed_changes
BEFORE UPDATE OR DELETE ON orders
FOR EACH ROW
EXECUTE FUNCTION fn_orders_forbid_placed_changes();

-- Позиции оформленного заказа нельзя добавлять, менять и удалять.
-- FOR SHARE ждёт, пока завершится параллельное оформление того же заказа.
-- +goose StatementBegin
CREATE FUNCTION fn_order_items_forbid_placed_changes()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP <> 'INSERT' THEN
        PERFORM 1 FROM orders WHERE id = OLD.order_id AND ordered_at IS NOT NULL FOR SHARE;
        IF FOUND THEN
            RAISE EXCEPTION 'order % is placed and cannot be changed', OLD.order_id
                USING ERRCODE = 'BR001';
        END IF;
    END IF;
    IF TG_OP <> 'DELETE' THEN
        PERFORM 1 FROM orders WHERE id = NEW.order_id AND ordered_at IS NOT NULL FOR SHARE;
        IF FOUND THEN
            RAISE EXCEPTION 'order % is placed and cannot be changed', NEW.order_id
                USING ERRCODE = 'BR001';
        END IF;
        RETURN NEW;
    END IF;
    RETURN OLD;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_order_items_forbid_placed_changes
BEFORE INSERT OR UPDATE OR DELETE ON order_items
FOR EACH ROW
EXECUTE FUNCTION fn_order_items_forbid_placed_changes();


-- +goose Down
DROP TRIGGER IF EXISTS trg_order_items_forbid_placed_changes ON order_items;
DROP FUNCTION IF EXISTS fn_order_items_forbid_placed_changes();
DROP TRIGGER IF EXISTS trg_orders_forbid_placed_changes ON orders;
DROP FUNCTION IF EXISTS fn_orders_forbid_placed_changes();
ALTER TABLE orders
    DROP CONSTRAINT IF EXISTS chk_order_total_price,
    DROP CONSTRAINT IF EXISTS chk_order_placed_total,
    DROP COLUMN IF EXISTS total_price,
    DROP COLUMN IF EXISTS ordered_at;
