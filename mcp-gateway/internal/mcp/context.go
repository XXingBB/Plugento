package mcp

import "context"

// UserContext 是经数据面传入的用户上下文，供 OAuth/OBO 令牌换取使用。
type UserContext struct {
	UserID    int64
	UserToken string
}

type userContextKey struct{}

func WithUserContext(ctx context.Context, user UserContext) context.Context {
	return context.WithValue(ctx, userContextKey{}, user)
}

func UserContextFrom(ctx context.Context) UserContext {
	if ctx == nil {
		return UserContext{}
	}
	if value, ok := ctx.Value(userContextKey{}).(UserContext); ok {
		return value
	}
	return UserContext{}
}
