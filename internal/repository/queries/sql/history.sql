-- name: InsertChange :one
INSERT INTO change_history (
    product_id,
    changes
) VALUES (
    sqlc.arg(product_id),
    sqlc.arg(changes)
) RETURNING
    id,
    product_id,
    changes,
    created_at;

-- name: GetHistoryRecordByID :many
SELECT 
    ch.id,
    ch.product_id,
    p.name AS product_name,
    ch.changes,
    ch.created_at
FROM change_history ch
JOIN products p ON p.id = ch.product_id
WHERE ch.product_id = $1;