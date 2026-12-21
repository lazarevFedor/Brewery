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
CREATE INDEX idx_template_bom_positions_parent_product ON template_bom_positions (parent_product_id);
CREATE INDEX idx_template_bom_positions_material ON template_bom_positions (material_id);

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

-- +goose StatementBegin
CREATE FUNCTION effective_bom_edges(p_template_id BIGINT, p_parent_id BIGINT)
RETURNS TABLE (position_id BIGINT, material_id BIGINT, material_amount NUMERIC, base BOOLEAN)
LANGUAGE sql STABLE AS $$
    SELECT p.id, p.material_id, p.material_amount, p.base
    FROM template_bom_positions p
    WHERE p.template_id = p_template_id AND p.parent_product_id = p_parent_id
    UNION ALL
    SELECT NULL::BIGINT, m.material_id, m.material_amount, m.base
    FROM materials m
    WHERE m.product_id = p_parent_id AND NOT EXISTS (
        SELECT 1
        FROM template_bom_positions p
        WHERE p.template_id = p_template_id
          AND p.parent_product_id = p_parent_id
          AND p.material_id = m.material_id
    );
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION calculate_variant_bom(p_variant_id BIGINT, p_template_id BIGINT, p_quantity NUMERIC)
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

-- +goose Down
DROP FUNCTION calculate_variant_bom(BIGINT, BIGINT, NUMERIC);
DROP FUNCTION effective_bom_edges(BIGINT, BIGINT);
DROP TABLE bom_position_predicates;
DROP TABLE template_bom_positions;
