package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/trallerdsI/beer-evaluation-api/pkg/auth"
	"github.com/trallerdsI/beer-evaluation-api/pkg/errors"
	"github.com/trallerdsI/beer-evaluation-api/pkg/response"
)

type contextKey string

// UserLookup reports whether a JWT subject still has an active account.
type UserLookup func(context.Context, string) (bool, error)

const (
	userIDContextKey contextKey = "user_id"
	roleContextKey   contextKey = "role"
)

// UserIDFromContext extrai o user_id injetado pelo middleware Auth.
func UserIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(userIDContextKey).(string)
	return v, ok
}

// RoleFromContext extrai o role (user/admin) injetado pelo middleware Auth.
func RoleFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(roleContextKey).(string)
	return v, ok
}

// WithUserID injeta o user_id (e role opcional) no contexto. Útil em testes.
func WithUserID(ctx context.Context, userID, role string) context.Context {
	ctx = context.WithValue(ctx, userIDContextKey, userID)
	if role != "" {
		ctx = context.WithValue(ctx, roleContextKey, role)
	}
	return ctx
}

// IsAdmin devolve true se o contexto tiver role de administrador.
func IsAdmin(ctx context.Context) bool {
	role, ok := RoleFromContext(ctx)
	return ok && role == "admin"
}

// Auth é um middleware de autenticação JWT que envolve um http.HandlerFunc.
// Injeta user_id e role no contexto da requisição.
// Uso: mux.HandleFunc("GET /api/v1/users/{id}", middleware.Auth(handler))
func Auth(next http.HandlerFunc) http.HandlerFunc {
	return authenticate(next, nil, false, false)
}

// AuthWithUserLookup rejects valid JWTs whose account has been deleted and
// fails closed if account status cannot be checked.
func AuthWithUserLookup(next http.HandlerFunc, lookup UserLookup) http.HandlerFunc {
	return authenticate(next, lookup, false, true)
}

func authenticate(next http.HandlerFunc, lookup UserLookup, adminOnly, checkAccount bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			response.SendProblem(w, errors.NewProblem(http.StatusUnauthorized, "unauthorized",
				"O cabeçalho de autorização é obrigatório."))
			return
		}

		// strings.Cut evita alocar um slice de partes (zero-alloc no hot path).
		scheme, token, ok := strings.Cut(authHeader, " ")
		if !ok || scheme != "Bearer" || token == "" {
			response.SendProblem(w, errors.NewProblem(http.StatusUnauthorized, "unauthorized",
				"Formato de autorização inválido. Use 'Bearer <token>'."))
			return
		}

		userID, role, err := auth.ValidateToken(token)
		if err != nil {
			slog.WarnContext(ctx, "invalid token", "err", err)
			response.SendProblem(w, errors.NewProblem(http.StatusUnauthorized, "invalid_token",
				"Token inválido ou expirado."))
			return
		}

		ctx = context.WithValue(ctx, userIDContextKey, userID)
		ctx = context.WithValue(ctx, roleContextKey, role)
		slog.InfoContext(ctx, "authenticated request", "user_id", userID, "role", role)

		if adminOnly && !IsAdmin(ctx) {
			response.SendProblem(w, errors.NewProblem(http.StatusForbidden, "forbidden",
				"É necessário privilégio de administrador."))
			return
		}

		if checkAccount {
			if lookup == nil {
				slog.ErrorContext(ctx, "account status lookup is not configured")
				response.SendProblem(w, errors.NewProblem(http.StatusServiceUnavailable, "service_unavailable",
					"Não foi possível verificar o estado da conta."))
				return
			}
			active, err := lookup(ctx, userID)
			if err != nil {
				slog.ErrorContext(ctx, "failed to verify account status", "err", err)
				response.SendProblem(w, errors.NewProblem(http.StatusServiceUnavailable, "service_unavailable",
					"Não foi possível verificar o estado da conta."))
				return
			}
			if !active {
				response.SendProblem(w, errors.NewProblem(http.StatusUnauthorized, "invalid_token",
					"Token inválido, expirado ou associado a uma conta removida."))
				return
			}
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

// RequireAdmin encapsula Auth e exige papel de administrador; caso contrário
// responde 403. Usado em rotas de gestão global (ex: listar/apagar utilizadores).
func RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return authenticate(next, nil, true, false)
}

// RequireAdminWithUserLookup also rejects admin tokens whose account was
// deleted, while preserving the normal 403 response for non-admin users.
func RequireAdminWithUserLookup(next http.HandlerFunc, lookup UserLookup) http.HandlerFunc {
	return authenticate(next, lookup, true, true)
}
