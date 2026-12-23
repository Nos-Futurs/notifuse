package domain

import "context"

type verifiedClickKey struct{}

func VerifiedClick(ctx context.Context) context.Context {
	return context.WithValue(ctx, verifiedClickKey{}, true)
}
func IsVerifiedClick(ctx context.Context) bool { return ctx.Value(verifiedClickKey{}) == true }
