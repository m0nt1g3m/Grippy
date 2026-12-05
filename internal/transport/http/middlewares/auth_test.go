package middlewares

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	domain_auth "Grippy/internal/domain/auth"

	"github.com/google/uuid"
)

type fakeTokenParser struct {
	claims *domain_auth.Claims
	err    error
}

func (p fakeTokenParser) ParseAccessToken(string) (*domain_auth.Claims, error) {
	return p.claims, p.err
}

func TestAuthMiddleware(t *testing.T) {
	userID := uuid.New()
	validClaims := &domain_auth.Claims{ID: userID, Username: "gopher"}

	tests := []struct {
		name       string
		header     string
		parser     fakeTokenParser
		wantStatus int
		wantNext   bool
	}{
		{
			name:       "valid token",
			header:     "Bearer valid-token",
			parser:     fakeTokenParser{claims: validClaims},
			wantStatus: http.StatusOK,
			wantNext:   true,
		},
		{
			name:       "missing header",
			header:     "",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "wrong scheme",
			header:     "Token valid-token",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "empty token",
			header:     "Bearer   ",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "invalid token",
			header:     "Bearer invalid-token",
			parser:     fakeTokenParser{err: domain_auth.ErrInvalidToken},
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nextCalled := false
			var gotUserID uuid.UUID

			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				gotUserID, _ = GetUserID(r.Context())
				w.WriteHeader(http.StatusOK)
			})

			handler := NewAuthMiddleware(tt.parser)(next)

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if nextCalled != tt.wantNext {
				t.Fatalf("next called = %v, want %v", nextCalled, tt.wantNext)
			}
			if tt.wantNext && gotUserID != userID {
				t.Errorf("user ID in context = %v, want %v", gotUserID, userID)
			}
		})
	}
}

func TestGetUserClaims(t *testing.T) {
	t.Run("returns claims from context", func(t *testing.T) {
		claims := &domain_auth.Claims{ID: uuid.New(), Username: "gopher"}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req = req.WithContext(context.WithValue(req.Context(), UserKey, claims))

		got, ok := GetUserClaims(req.Context())
		if !ok {
			t.Fatal("GetUserClaims() ok = false, want true")
		}
		if got != claims {
			t.Errorf("GetUserClaims() = %+v, want %+v", got, claims)
		}
	})

	t.Run("returns false without claims", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)

		if _, ok := GetUserClaims(req.Context()); ok {
			t.Error("GetUserClaims() ok = true, want false")
		}
	})
}
