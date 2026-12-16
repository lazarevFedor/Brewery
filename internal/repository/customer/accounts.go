package customer

import "context"

func (r *Repository) Account(ctx context.Context, username string) (int64, string, int64, error) {
	var id, revision int64
	var hash string
	err := r.Pool.QueryRow(ctx, "SELECT customer_id,password_hash,revision FROM customer_accounts WHERE username=$1", username).Scan(&id, &hash, &revision)
	return id, hash, revision, err
}
func (r *Repository) Register(ctx context.Context, name, username, hash string) error {
	_, err := r.Pool.Exec(ctx, `WITH client AS (INSERT INTO customers(name) VALUES ($1) RETURNING id)
 INSERT INTO customer_accounts(customer_id,username,password_hash) SELECT id,$2,$3 FROM client`, name, username, hash)
	return err
}
