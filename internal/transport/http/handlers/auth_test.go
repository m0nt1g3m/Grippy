package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	app_auth "Grippy/internal/application/auth"
	domain_auth "Grippy/internal/domain/auth"
	domain_user "Grippy/internal/domain/user"
	"Grippy/internal/infrastructure/logging"
	"Grippy/internal/transport/http/dto"

	"go.uber.org/zap"
)

type fakeAuthService struct {
	signUpFn               func(context.Context, app_auth.SignUpInput) (*domain_user.User, error)
	signInFn               func(context.Context, app_auth.SignInInput) (*domain_auth.TokenPair, error)
	refreshFn              func(context.Context, app_auth.RefreshInput) (*domain_auth.TokenPair, error)
	logoutFn               func(context.Context, app_auth.LogoutInput) error
	validateRefreshTokenFn func(context.Context, string) error
}

func (f *fakeAuthService) SignUp(ctx context.Context, input app_auth.SignUpInput) (*domain_user.User, error) {
	if f.signUpFn == nil {
		return nil, errors.New("unexpected SignUp call")
	}
	return f.signUpFn(ctx, input)
}

func (f *fakeAuthService) SignIn(ctx context.Context, input app_auth.SignInInput) (*domain_auth.TokenPair, error) {
	if f.signInFn == nil {
		return nil, errors.New("unexpected SignIn call")
	}
	return f.signInFn(ctx, input)
}

func (f *fakeAuthService) Refresh(ctx context.Context, input app_auth.RefreshInput) (*domain_auth.TokenPair, error) {
	if f.refreshFn == nil {
		return nil, errors.New("unexpected Refresh call")
	}
	return f.refreshFn(ctx, input)
}

func (f *fakeAuthService) Logout(ctx context.Context, input app_auth.LogoutInput) error {
	if f.logoutFn == nil {
		return errors.New("unexpected Logout call")
	}
	return f.logoutFn(ctx, input)
}

func (f *fakeAuthService) ValidateRefreshToken(ctx context.Context, token string) error {
	if f.validateRefreshTokenFn == nil {
		return errors.New("unexpected ValidateRefreshToken call")
	}
	return f.validateRefreshTokenFn(ctx, token)
}

func newTestAuthHandler(svc AuthService) *AuthHandler {
	logger := &logging.Logger{SugaredLogger: zap.NewNop().Sugar()}
	return NewAuthHandler(svc, logger, time.Hour, false)
}

func TestAuthHandler_SignUp(t *testing.T) {
	newUser := func(t *testing.T) *domain_user.User {
		t.Helper()
		u, err := domain_user.NewUser("test@example.com", "gopher", "hashed-password")
		if err != nil {
			t.Fatalf("failed to create user: %v", err)
		}
		return u
	}

	t.Run("returns created user", func(t *testing.T) {
		u := newUser(t)
		svc := &fakeAuthService{
			signUpFn: func(_ context.Context, input app_auth.SignUpInput) (*domain_user.User, error) {
				if input.Email != "test@example.com" || input.Username != "gopher" {
					t.Errorf("unexpected input: %+v", input)
				}
				return u, nil
			},
		}
		handler := newTestAuthHandler(svc)

		req := httptest.NewRequest(http.MethodPost, "/sign_up", strings.NewReader(
			`{"email":"test@example.com","username":"gopher","password":"secret123"}`,
		))
		rec := httptest.NewRecorder()

		handler.SignUp(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusCreated, rec.Body.String())
		}

		var resp dto.UserResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.ID != u.ID() || resp.Email != u.Email() || resp.Username != u.Username() {
			t.Errorf("unexpected response: %+v", resp)
		}
	})

	t.Run("rejects invalid body", func(t *testing.T) {
		handler := newTestAuthHandler(&fakeAuthService{})

		req := httptest.NewRequest(http.MethodPost, "/sign_up", strings.NewReader(`{`))
		rec := httptest.NewRecorder()

		handler.SignUp(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("maps domain errors to status codes", func(t *testing.T) {
		tests := []struct {
			name       string
			err        error
			wantStatus int
		}{
			{"weak password", domain_user.ErrWeakPassword, http.StatusBadRequest},
			{"invalid email", domain_user.ErrInvalidEmail, http.StatusBadRequest},
			{"duplicate email", domain_user.ErrUserAlreadyExists, http.StatusConflict},
			{"duplicate username", domain_user.ErrUsernameAlreadyExists, http.StatusConflict},
			{"unexpected error", errors.New("boom"), http.StatusInternalServerError},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				svc := &fakeAuthService{
					signUpFn: func(context.Context, app_auth.SignUpInput) (*domain_user.User, error) {
						return nil, tt.err
					},
				}
				handler := newTestAuthHandler(svc)

				req := httptest.NewRequest(http.MethodPost, "/sign_up", strings.NewReader(
					`{"email":"test@example.com","username":"gopher","password":"secret123"}`,
				))
				rec := httptest.NewRecorder()

				handler.SignUp(rec, req)

				if rec.Code != tt.wantStatus {
					t.Fatalf("status = %d, want %d; body = %s", rec.Code, tt.wantStatus, rec.Body.String())
				}
			})
		}
	})

	t.Run("rejects sign up when already signed in", func(t *testing.T) {
		svc := &fakeAuthService{
			validateRefreshTokenFn: func(context.Context, string) error { return nil },
		}
		handler := newTestAuthHandler(svc)

		req := httptest.NewRequest(http.MethodPost, "/sign_up", strings.NewReader(`{}`))
		req.AddCookie(&http.Cookie{Name: "refresh_token", Value: "valid-token"})
		rec := httptest.NewRecorder()

		handler.SignUp(rec, req)

		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusConflict, rec.Body.String())
		}
	})
}

func TestAuthHandler_SignIn(t *testing.T) {
	t.Run("returns access token and sets refresh cookie", func(t *testing.T) {
		svc := &fakeAuthService{
			signInFn: func(_ context.Context, input app_auth.SignInInput) (*domain_auth.TokenPair, error) {
				if input.Email != "test@example.com" || input.Password != "secret123" {
					t.Errorf("unexpected input: %+v", input)
				}
				return &domain_auth.TokenPair{AccessToken: "access-token", RefreshToken: "refresh-token"}, nil
			},
		}
		handler := newTestAuthHandler(svc)

		req := httptest.NewRequest(http.MethodPost, "/sign_in", strings.NewReader(
			`{"email":"test@example.com","password":"secret123"}`,
		))
		rec := httptest.NewRecorder()

		handler.SignIn(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
		}

		var body map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if body["access_token"] != "access-token" {
			t.Errorf("access_token = %q, want %q", body["access_token"], "access-token")
		}

		cookie := findCookie(rec, "refresh_token")
		if cookie == nil {
			t.Fatal("refresh_token cookie was not set")
		}
		if cookie.Value != "refresh-token" {
			t.Errorf("cookie value = %q, want %q", cookie.Value, "refresh-token")
		}
		if !cookie.HttpOnly {
			t.Error("refresh cookie must be HttpOnly")
		}
		if cookie.Path != "/api/v1/auth" {
			t.Errorf("cookie path = %q, want %q", cookie.Path, "/api/v1/auth")
		}
	})

	t.Run("rejects invalid credentials", func(t *testing.T) {
		svc := &fakeAuthService{
			signInFn: func(context.Context, app_auth.SignInInput) (*domain_auth.TokenPair, error) {
				return nil, domain_user.ErrInvalidCredentials
			},
		}
		handler := newTestAuthHandler(svc)

		req := httptest.NewRequest(http.MethodPost, "/sign_in", strings.NewReader(
			`{"email":"test@example.com","password":"wrong"}`,
		))
		rec := httptest.NewRecorder()

		handler.SignIn(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})

	t.Run("rejects invalid body", func(t *testing.T) {
		handler := newTestAuthHandler(&fakeAuthService{})

		req := httptest.NewRequest(http.MethodPost, "/sign_in", strings.NewReader(`{`))
		rec := httptest.NewRecorder()

		handler.SignIn(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})
}

func TestAuthHandler_Refresh(t *testing.T) {
	t.Run("rejects missing cookie", func(t *testing.T) {
		handler := newTestAuthHandler(&fakeAuthService{})

		req := httptest.NewRequest(http.MethodPost, "/refresh_token", nil)
		rec := httptest.NewRecorder()

		handler.Refresh(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})

	t.Run("returns new tokens", func(t *testing.T) {
		svc := &fakeAuthService{
			refreshFn: func(_ context.Context, input app_auth.RefreshInput) (*domain_auth.TokenPair, error) {
				if input.RefreshToken != "old-refresh" {
					t.Errorf("refresh token = %q, want %q", input.RefreshToken, "old-refresh")
				}
				return &domain_auth.TokenPair{AccessToken: "new-access", RefreshToken: "new-refresh"}, nil
			},
		}
		handler := newTestAuthHandler(svc)

		req := httptest.NewRequest(http.MethodPost, "/refresh_token", nil)
		req.AddCookie(&http.Cookie{Name: "refresh_token", Value: "old-refresh"})
		rec := httptest.NewRecorder()

		handler.Refresh(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
		}

		cookie := findCookie(rec, "refresh_token")
		if cookie == nil || cookie.Value != "new-refresh" {
			t.Fatalf("refresh cookie = %+v, want value %q", cookie, "new-refresh")
		}
	})

	t.Run("clears cookie on invalid token", func(t *testing.T) {
		svc := &fakeAuthService{
			refreshFn: func(context.Context, app_auth.RefreshInput) (*domain_auth.TokenPair, error) {
				return nil, domain_auth.ErrInvalidToken
			},
		}
		handler := newTestAuthHandler(svc)

		req := httptest.NewRequest(http.MethodPost, "/refresh_token", nil)
		req.AddCookie(&http.Cookie{Name: "refresh_token", Value: "invalid"})
		rec := httptest.NewRecorder()

		handler.Refresh(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}

		cookie := findCookie(rec, "refresh_token")
		if cookie == nil || cookie.MaxAge >= 0 {
			t.Fatalf("refresh cookie was not cleared: %+v", cookie)
		}
	})
}

func TestAuthHandler_Logout(t *testing.T) {
	t.Run("logs out without cookie", func(t *testing.T) {
		handler := newTestAuthHandler(&fakeAuthService{})

		req := httptest.NewRequest(http.MethodPost, "/logout", nil)
		rec := httptest.NewRecorder()

		handler.Logout(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
	})

	t.Run("deletes session and clears cookie", func(t *testing.T) {
		var deletedToken string
		svc := &fakeAuthService{
			logoutFn: func(_ context.Context, input app_auth.LogoutInput) error {
				deletedToken = input.RefreshToken
				return nil
			},
		}
		handler := newTestAuthHandler(svc)

		req := httptest.NewRequest(http.MethodPost, "/logout", nil)
		req.AddCookie(&http.Cookie{Name: "refresh_token", Value: "refresh-token"})
		rec := httptest.NewRecorder()

		handler.Logout(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if deletedToken != "refresh-token" {
			t.Errorf("deleted token = %q, want %q", deletedToken, "refresh-token")
		}

		cookie := findCookie(rec, "refresh_token")
		if cookie == nil || cookie.MaxAge >= 0 {
			t.Fatalf("refresh cookie was not cleared: %+v", cookie)
		}
	})
}

func findCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}
