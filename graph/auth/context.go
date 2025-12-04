package auth

import (
	"context"

	"example.com/go-todo/dbmodel"
)

type ctxKey string

const (
	userKey   ctxKey = "user" // *dbmodel.user
	userIDKey ctxKey = "uid"  // 文字列IDだけをいれる時用
)

// WithUser: ctxに*dbmodel.Userを入れる（サーバー側/ミドルウェアで使用）
func WithUser(ctx context.Context, u *dbmodel.User) context.Context {
	return context.WithValue(ctx, userKey, u)
}

// CurrentUser: ctxから*dbmodel.Userを取り出す（Resolverで使用）
func CurrentUser(ctx context.Context) *dbmodel.User {
	v := ctx.Value(userKey)
	if u, ok := v.(*dbmodel.User); ok {
		return u
	}
	return nil
}

// WithUserID: 文字列IDだけいれる軽い版（デバックやセッション直後に）
func WithUserID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, userIDKey, id)
}

// CurrentUserID: 文字列IDだけ取り出す軽い版
func CurrentUserID(ctx context.Context) string {
	if v := ctx.Value(userIDKey); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}
