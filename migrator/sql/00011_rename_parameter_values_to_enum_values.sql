-- +goose Up
-- Таблица значений перечислений называется так же, как сущность в API и коде: enum_values.
ALTER TABLE parameter_values RENAME TO enum_values;
ALTER TABLE enum_values RENAME CONSTRAINT parameter_values_pkey TO enum_values_pkey;
ALTER TABLE enum_values RENAME CONSTRAINT uq_parameter_values_id_parameter TO uq_enum_values_id_parameter;
ALTER TABLE enum_values RENAME CONSTRAINT parameter_values_enum_parameter_id_fkey TO enum_values_enum_parameter_id_fkey;
ALTER TABLE enum_values RENAME CONSTRAINT chk_parameter_value_price TO chk_enum_value_price;
ALTER INDEX parameters_values_enum_parameters_id RENAME TO idx_enum_values_enum_parameter_id;
ALTER SEQUENCE parameter_values_id_seq RENAME TO enum_values_id_seq;

-- Тела функций хранятся текстом и не меняются при переименовании таблицы,
-- поэтому функции триггеров пересоздаются с новым именем.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.fn_enum_values_reorder_before()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE
    max_pos integer;
BEGIN
    -- Internal position shifts executed by this trigger must not trigger reordering again.
    IF pg_trigger_depth() > 1 THEN
        RETURN NEW;
    END IF;

    IF TG_OP = 'INSERT' THEN
        PERFORM 1 FROM enum_values WHERE enum_parameter_id = NEW.enum_parameter_id FOR UPDATE;

        SELECT COUNT(*) INTO max_pos
        FROM enum_values
        WHERE enum_parameter_id = NEW.enum_parameter_id;

        IF NEW.position IS NULL OR NEW.position < 1 THEN
            NEW.position := max_pos + 1;
        ELSIF NEW.position > max_pos + 1 THEN
            NEW.position := max_pos + 1;
        END IF;

        UPDATE enum_values
        SET position = position + 1
        WHERE enum_parameter_id = NEW.enum_parameter_id
          AND position >= NEW.position;

        RETURN NEW;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF NEW.position IS NULL THEN
            NEW.position := OLD.position;
        END IF;

        IF NEW.enum_parameter_id = OLD.enum_parameter_id THEN
            PERFORM 1 FROM enum_values WHERE enum_parameter_id = NEW.enum_parameter_id FOR UPDATE;

            SELECT COUNT(*) INTO max_pos
            FROM enum_values
            WHERE enum_parameter_id = NEW.enum_parameter_id
              AND id <> OLD.id;

            IF NEW.position < 1 THEN
                NEW.position := 1;
            ELSIF NEW.position > max_pos + 1 THEN
                NEW.position := max_pos + 1;
            END IF;

            IF NEW.position < OLD.position THEN
                UPDATE enum_values
                SET position = position + 1
                WHERE enum_parameter_id = OLD.enum_parameter_id
                  AND id <> OLD.id
                  AND position >= NEW.position
                  AND position < OLD.position;
            ELSIF NEW.position > OLD.position THEN
                UPDATE enum_values
                SET position = position - 1
                WHERE enum_parameter_id = OLD.enum_parameter_id
                  AND id <> OLD.id
                  AND position > OLD.position
                  AND position <= NEW.position;
            END IF;

            RETURN NEW;
        END IF;

        -- Move between classes: compact old class and insert in new class position.
        PERFORM 1 FROM enum_values WHERE enum_parameter_id IN (OLD.enum_parameter_id, NEW.enum_parameter_id) FOR UPDATE;

        UPDATE enum_values
        SET position = position - 1
        WHERE enum_parameter_id = OLD.enum_parameter_id
          AND position > OLD.position;

        SELECT COUNT(*) INTO max_pos
        FROM enum_values
        WHERE enum_parameter_id = NEW.enum_parameter_id;

        IF NEW.position < 1 THEN
            NEW.position := 1;
        ELSIF NEW.position > max_pos + 1 THEN
            NEW.position := max_pos + 1;
        END IF;

        UPDATE enum_values
        SET position = position + 1
        WHERE enum_parameter_id = NEW.enum_parameter_id
          AND position >= NEW.position;

        RETURN NEW;
    END IF;

    RETURN NEW;
END;
$function$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.fn_enum_values_reorder_after_delete()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    IF pg_trigger_depth() > 1 THEN
        RETURN OLD;
    END IF;

    UPDATE enum_values
    SET position = position - 1
    WHERE enum_parameter_id = OLD.enum_parameter_id
      AND position > OLD.position;

    RETURN OLD;
END;
$function$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.cleanup_unassigned_product_parameters()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    -- Preserve the foreign-key restrictions when deleting a parameter definition.
    IF pg_trigger_depth() > 1 THEN
        RETURN NEW;
    END IF;

    DELETE FROM products_parameters pp
    USING products p
    WHERE pp.product_id = p.id AND p.class_id = NEW.id
      AND (
          (pp.range_parameter IS NOT NULL
              AND NOT COALESCE(pp.range_parameter = ANY(NEW.numeric_parameter_ids), FALSE))
          OR (pp.enum_value_id IS NOT NULL AND NOT EXISTS (
              SELECT 1 FROM enum_values pv
              WHERE pv.id = pp.enum_value_id
                AND pv.enum_parameter_id = ANY(NEW.enum_parameter_ids)
          ))
      );
    RETURN NEW;
END;
$function$;
-- +goose StatementEnd


-- +goose Down
ALTER TABLE enum_values RENAME TO parameter_values;
ALTER TABLE parameter_values RENAME CONSTRAINT enum_values_pkey TO parameter_values_pkey;
ALTER TABLE parameter_values RENAME CONSTRAINT uq_enum_values_id_parameter TO uq_parameter_values_id_parameter;
ALTER TABLE parameter_values RENAME CONSTRAINT enum_values_enum_parameter_id_fkey TO parameter_values_enum_parameter_id_fkey;
ALTER TABLE parameter_values RENAME CONSTRAINT chk_enum_value_price TO chk_parameter_value_price;
ALTER INDEX idx_enum_values_enum_parameter_id RENAME TO parameters_values_enum_parameters_id;
ALTER SEQUENCE enum_values_id_seq RENAME TO parameter_values_id_seq;

-- Тела функций хранятся текстом и не меняются при переименовании таблицы,
-- поэтому функции триггеров пересоздаются с новым именем.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.fn_enum_values_reorder_before()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE
    max_pos integer;
BEGIN
    -- Internal position shifts executed by this trigger must not trigger reordering again.
    IF pg_trigger_depth() > 1 THEN
        RETURN NEW;
    END IF;

    IF TG_OP = 'INSERT' THEN
        PERFORM 1 FROM parameter_values WHERE enum_parameter_id = NEW.enum_parameter_id FOR UPDATE;

        SELECT COUNT(*) INTO max_pos
        FROM parameter_values
        WHERE enum_parameter_id = NEW.enum_parameter_id;

        IF NEW.position IS NULL OR NEW.position < 1 THEN
            NEW.position := max_pos + 1;
        ELSIF NEW.position > max_pos + 1 THEN
            NEW.position := max_pos + 1;
        END IF;

        UPDATE parameter_values
        SET position = position + 1
        WHERE enum_parameter_id = NEW.enum_parameter_id
          AND position >= NEW.position;

        RETURN NEW;
    END IF;

    IF TG_OP = 'UPDATE' THEN
        IF NEW.position IS NULL THEN
            NEW.position := OLD.position;
        END IF;

        IF NEW.enum_parameter_id = OLD.enum_parameter_id THEN
            PERFORM 1 FROM parameter_values WHERE enum_parameter_id = NEW.enum_parameter_id FOR UPDATE;

            SELECT COUNT(*) INTO max_pos
            FROM parameter_values
            WHERE enum_parameter_id = NEW.enum_parameter_id
              AND id <> OLD.id;

            IF NEW.position < 1 THEN
                NEW.position := 1;
            ELSIF NEW.position > max_pos + 1 THEN
                NEW.position := max_pos + 1;
            END IF;

            IF NEW.position < OLD.position THEN
                UPDATE parameter_values
                SET position = position + 1
                WHERE enum_parameter_id = OLD.enum_parameter_id
                  AND id <> OLD.id
                  AND position >= NEW.position
                  AND position < OLD.position;
            ELSIF NEW.position > OLD.position THEN
                UPDATE parameter_values
                SET position = position - 1
                WHERE enum_parameter_id = OLD.enum_parameter_id
                  AND id <> OLD.id
                  AND position > OLD.position
                  AND position <= NEW.position;
            END IF;

            RETURN NEW;
        END IF;

        -- Move between classes: compact old class and insert in new class position.
        PERFORM 1 FROM parameter_values WHERE enum_parameter_id IN (OLD.enum_parameter_id, NEW.enum_parameter_id) FOR UPDATE;

        UPDATE parameter_values
        SET position = position - 1
        WHERE enum_parameter_id = OLD.enum_parameter_id
          AND position > OLD.position;

        SELECT COUNT(*) INTO max_pos
        FROM parameter_values
        WHERE enum_parameter_id = NEW.enum_parameter_id;

        IF NEW.position < 1 THEN
            NEW.position := 1;
        ELSIF NEW.position > max_pos + 1 THEN
            NEW.position := max_pos + 1;
        END IF;

        UPDATE parameter_values
        SET position = position + 1
        WHERE enum_parameter_id = NEW.enum_parameter_id
          AND position >= NEW.position;

        RETURN NEW;
    END IF;

    RETURN NEW;
END;
$function$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.fn_enum_values_reorder_after_delete()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    IF pg_trigger_depth() > 1 THEN
        RETURN OLD;
    END IF;

    UPDATE parameter_values
    SET position = position - 1
    WHERE enum_parameter_id = OLD.enum_parameter_id
      AND position > OLD.position;

    RETURN OLD;
END;
$function$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.cleanup_unassigned_product_parameters()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    -- Preserve the foreign-key restrictions when deleting a parameter definition.
    IF pg_trigger_depth() > 1 THEN
        RETURN NEW;
    END IF;

    DELETE FROM products_parameters pp
    USING products p
    WHERE pp.product_id = p.id AND p.class_id = NEW.id
      AND (
          (pp.range_parameter IS NOT NULL
              AND NOT COALESCE(pp.range_parameter = ANY(NEW.numeric_parameter_ids), FALSE))
          OR (pp.enum_value_id IS NOT NULL AND NOT EXISTS (
              SELECT 1 FROM parameter_values pv
              WHERE pv.id = pp.enum_value_id
                AND pv.enum_parameter_id = ANY(NEW.enum_parameter_ids)
          ))
      );
    RETURN NEW;
END;
$function$;
-- +goose StatementEnd
