-- +goose Up
ALTER TABLE template_bom_positions
    ADD COLUMN amount_parameter_id BIGINT REFERENCES range_parameters(id) ON DELETE RESTRICT;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION calculate_variant_bom(p_variant_id BIGINT, p_template_id BIGINT, p_quantity NUMERIC)
RETURNS TABLE (
    product_id BIGINT, material_id BIGINT, material_amount NUMERIC, total_amount NUMERIC,
    base BOOLEAN, has_children BOOLEAN, depth INTEGER, cyclic BOOLEAN, sort_path BIGINT[]
)
LANGUAGE sql STABLE AS $$
    WITH RECURSIVE
    variant_values AS MATERIALIZED (
        SELECT range_parameter, numeric_value, enum_parameter_id, enum_value_id
        FROM products_parameters
        WHERE product_id = p_variant_id
    ), matching_positions AS MATERIALIZED (
        SELECT p.id
        FROM template_bom_positions p
        WHERE p.template_id = p_template_id
          AND (
            NOT EXISTS (SELECT 1 FROM bom_position_predicates bp WHERE bp.position_id = p.id)
            OR EXISTS (
                SELECT 1
                FROM bom_position_predicates bp
                LEFT JOIN variant_values v
                  ON v.range_parameter = bp.range_parameter_id OR v.enum_parameter_id = bp.enum_parameter_id
                WHERE bp.position_id = p.id
                GROUP BY bp.group_no
                HAVING bool_and(COALESCE(
                    CASE
                      WHEN bp.range_parameter_id IS NOT NULL THEN
                        CASE bp.operator
                          WHEN '='  THEN v.numeric_value = bp.numeric_value
                          WHEN '<>' THEN v.numeric_value <> bp.numeric_value
                          WHEN '<'  THEN v.numeric_value < bp.numeric_value
                          WHEN '<=' THEN v.numeric_value <= bp.numeric_value
                          WHEN '>'  THEN v.numeric_value > bp.numeric_value
                          WHEN '>=' THEN v.numeric_value >= bp.numeric_value
                        END
                      ELSE
                        CASE bp.operator
                          WHEN '='  THEN v.enum_value_id = bp.enum_value_id
                          WHEN '<>' THEN v.enum_value_id <> bp.enum_value_id
                        END
                    END, FALSE
                ))
            )
          )
    ), position_amounts AS MATERIALIZED (
        SELECT p.id, CASE WHEN p.amount_parameter_id IS NULL THEN p.material_amount
                          ELSE v.numeric_value END AS amount
        FROM template_bom_positions p
        JOIN matching_positions m ON m.id = p.id
        LEFT JOIN variant_values v ON v.range_parameter = p.amount_parameter_id
    ), walk AS (
        SELECT NULL::BIGINT AS product_id, p_template_id AS material_id, NULL::NUMERIC AS material_amount,
               p_quantity AS total_amount, FALSE AS base, ARRAY[p_template_id] AS products_path,
               FALSE AS cyclic, ARRAY[]::BIGINT[] AS sort_path
        UNION ALL
        SELECT w.material_id, e.material_id, a.amount, w.total_amount * a.amount,
               e.base, w.products_path || e.material_id, e.material_id = ANY(w.products_path),
               w.sort_path || ARRAY[e.material_id, COALESCE(e.position_id, 0)]
        FROM walk w
        CROSS JOIN LATERAL effective_bom_edges(p_template_id, w.material_id) e
        LEFT JOIN position_amounts p ON p.id = e.position_id
        CROSS JOIN LATERAL (
            SELECT CASE WHEN e.position_id IS NULL THEN e.material_amount ELSE p.amount END AS amount
        ) a
        WHERE NOT w.cyclic AND a.amount > 0
    )
    SELECT w.product_id, w.material_id, w.material_amount, w.total_amount, w.base,
           EXISTS (SELECT 1 FROM effective_bom_edges(p_template_id, w.material_id)),
           cardinality(w.products_path) - 1, w.cyclic, w.sort_path
    FROM walk w
    WHERE w.product_id IS NOT NULL;
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION calculate_variant_bom(p_variant_id BIGINT, p_template_id BIGINT, p_quantity NUMERIC)
RETURNS TABLE (
    product_id BIGINT, material_id BIGINT, material_amount NUMERIC, total_amount NUMERIC,
    base BOOLEAN, has_children BOOLEAN, depth INTEGER, cyclic BOOLEAN, sort_path BIGINT[]
)
LANGUAGE sql STABLE AS $$
    WITH RECURSIVE
    variant_values AS MATERIALIZED (
        SELECT range_parameter, numeric_value, enum_parameter_id, enum_value_id
        FROM products_parameters
        WHERE product_id = p_variant_id
    ), matching_positions AS MATERIALIZED (
        SELECT p.id
        FROM template_bom_positions p
        WHERE p.template_id = p_template_id
          AND (
            NOT EXISTS (SELECT 1 FROM bom_position_predicates bp WHERE bp.position_id = p.id)
            OR EXISTS (
                SELECT 1
                FROM bom_position_predicates bp
                LEFT JOIN variant_values v
                  ON v.range_parameter = bp.range_parameter_id OR v.enum_parameter_id = bp.enum_parameter_id
                WHERE bp.position_id = p.id
                GROUP BY bp.group_no
                HAVING bool_and(COALESCE(
                    CASE
                      WHEN bp.range_parameter_id IS NOT NULL THEN
                        CASE bp.operator
                          WHEN '='  THEN v.numeric_value = bp.numeric_value
                          WHEN '<>' THEN v.numeric_value <> bp.numeric_value
                          WHEN '<'  THEN v.numeric_value < bp.numeric_value
                          WHEN '<=' THEN v.numeric_value <= bp.numeric_value
                          WHEN '>'  THEN v.numeric_value > bp.numeric_value
                          WHEN '>=' THEN v.numeric_value >= bp.numeric_value
                        END
                      ELSE
                        CASE bp.operator
                          WHEN '='  THEN v.enum_value_id = bp.enum_value_id
                          WHEN '<>' THEN v.enum_value_id <> bp.enum_value_id
                        END
                    END, FALSE
                ))
            )
          )
    ), walk AS (
        SELECT NULL::BIGINT AS product_id, p_template_id AS material_id, NULL::NUMERIC AS material_amount,
               p_quantity AS total_amount, FALSE AS base, ARRAY[p_template_id] AS products_path,
               FALSE AS cyclic, ARRAY[]::BIGINT[] AS sort_path
        UNION ALL
        SELECT w.material_id, e.material_id, e.material_amount, w.total_amount * e.material_amount,
               e.base, w.products_path || e.material_id, e.material_id = ANY(w.products_path),
               w.sort_path || ARRAY[e.material_id, COALESCE(e.position_id, 0)]
        FROM walk w
        CROSS JOIN LATERAL effective_bom_edges(p_template_id, w.material_id) e
        LEFT JOIN matching_positions p ON p.id = e.position_id
        WHERE NOT w.cyclic AND (e.position_id IS NULL OR p.id IS NOT NULL)
    )
    SELECT w.product_id, w.material_id, w.material_amount, w.total_amount, w.base,
           EXISTS (SELECT 1 FROM effective_bom_edges(p_template_id, w.material_id)),
           cardinality(w.products_path) - 1, w.cyclic, w.sort_path
    FROM walk w
    WHERE w.product_id IS NOT NULL;
$$;
-- +goose StatementEnd

ALTER TABLE template_bom_positions DROP COLUMN amount_parameter_id;
