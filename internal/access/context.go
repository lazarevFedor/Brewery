// Package access carries the authenticated customer scope through the request.
package access

import "context"

type customerKey struct{}

func WithCustomer(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, customerKey{}, id)
}

// CustomerID returns zero for the unrestricted administrator.
func CustomerID(ctx context.Context) int64 { id, _ := ctx.Value(customerKey{}).(int64); return id }
