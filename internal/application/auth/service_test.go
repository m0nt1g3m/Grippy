package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	domain_auth "Grippy/internal/domain/auth"
	"Grippy/internal/domain/user"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type fakeUserRepository struct {
	byEmail    map[string]*user.User
	byUsername map[string]*user.User
	saveErr    error
}

func newFakeUserRepository() *fakeUserRepository {
	return &fakeUserRepository{
		byEmail:    make(map[string]*user.User),
		byUsername: make(map[string]*user.User),
	}
}

func (r *fakeUserRepository) Save(_ context.Context, u *user.User) (*user.User, error) {
	if r.saveErr != nil {
		return nil, r.saveErr
	}
	r.byEmail[u.Email()] = u
	r.byUsername[u.Username()] = u
	return u, nil
}

func (r *fakeUserRepository) GetByEmail(_ context.Context, email string) (*user.User, error) {
	u, ok := r.byEmail[email]
	if !ok {
		return nil, user.ErrUserNotFound
	}
	return u, nil
}

func (r *fakeUserRepository) GetByUsername(_ context.Context, username string) (*user.User, error) {
	u, ok := r.byUsername[username]
	if !ok {
		return nil, user.ErrUserNotFound
	}
	return u, nil
}

type fakeSessionRepository struct {
	sessions  map[string]*domain_auth.RefreshSession
	deleted   map[string]bool
	createErr error
	getErr    error
	deleteErr error
}

func newFakeSessionRepository() *fakeSessionRepository {
	return &fakeSessionRepository{
		sessions: make(map[string]*domain_auth.RefreshSession),
		deleted:  make(map[string]bool),
	}
}

func (r *fakeSessionRepository) CreateSession(_ context.Context, s *domain_auth.RefreshSession) error {
	if r.createErr != nil {
		return r.createErr
	}
	r.sessions[s.RefreshToken()] = s
	return nil
}

func (r *fakeSessionRepository) GetSessionByToken(_ context.Context, token string) (*domain_auth.RefreshSession, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	s, ok := r.sessions[token]
	if !ok {
		return nil, domain_auth.ErrSessionNotFound
	}
	return s, nil
}

func (r *fakeSessionRepository) DeleteSession(_ context.Context, token string) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	delete(r.sessions, token)
	r.deleted[token] = true
	return nil
}

func newTestService(t *testing.T) (*Service, *fakeUserRepository, *fakeSessionRepository) {
	t.Helper()

	users := newFakeUserRepository()
	sessions := newFakeSessionRepository()

	return NewService(
		sessions,
		users,
		"access-secret",
		"refresh-secret",
		time.Minute,
		time.Hour,
	), users, sessions
}

func TestService_SignUp(t *testing.T) {
	t.Run("creates user and hashes password", func(t *testing.T) {
		svc, _, _ := newTestService(t)

		u, err := svc.SignUp(context.Background(), SignUpInput{
			Email:    "  Test@Example.COM ",
			Username: " gopher ",
			Password: "secret123",
		})
		if err != nil {
			t.Fatalf("SignUp() error = %v", err)
		}

		if u.Email() != "test@example.com" {
			t.Errorf("Email() = %q, want %q", u.Email(), "test@example.com")
		}
		if u.Username() != "gopher" {
			t.Errorf("Username() = %q, want %q", u.Username(), "gopher")
		}
		if u.PasswordHash() == "secret123" {
			t.Error("password was not hashed")
		}
		if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash()), []byte("secret123")); err != nil {
			t.Errorf("password hash does not match password: %v", err)
		}
	})

	t.Run("rejects weak password", func(t *testing.T) {
		svc, _, _ := newTestService(t)

		_, err := svc.SignUp(context.Background(), SignUpInput{
			Email:    "test@example.com",
			Username: "gopher",
			Password: "123",
		})

		if !errors.Is(err, user.ErrWeakPassword) {
			t.Fatalf("SignUp() error = %v, want %v", err, user.ErrWeakPassword)
		}
	})

	t.Run("rejects duplicate email", func(t *testing.T) {
		svc, users, _ := newTestService(t)
		existing, _ := user.NewUser("test@example.com", "other", "hashed-password")
		users.byEmail[existing.Email()] = existing
		users.byUsername[existing.Username()] = existing

		_, err := svc.SignUp(context.Background(), SignUpInput{
			Email:    "test@example.com",
			Username: "gopher",
			Password: "secret123",
		})

		if !errors.Is(err, user.ErrUserAlreadyExists) {
			t.Fatalf("SignUp() error = %v, want %v", err, user.ErrUserAlreadyExists)
		}
	})

	t.Run("rejects duplicate username", func(t *testing.T) {
		svc, users, _ := newTestService(t)
		existing, _ := user.NewUser("other@example.com", "gopher", "hashed-password")
		users.byEmail[existing.Email()] = existing
		users.byUsername[existing.Username()] = existing

		_, err := svc.SignUp(context.Background(), SignUpInput{
			Email:    "test@example.com",
			Username: "gopher",
			Password: "secret123",
		})

		if !errors.Is(err, user.ErrUsernameAlreadyExists) {
			t.Fatalf("SignUp() error = %v, want %v", err, user.ErrUsernameAlreadyExists)
		}
	})

	t.Run("propagates repository error", func(t *testing.T) {
		svc, users, _ := newTestService(t)
		users.saveErr = errors.New("db is down")

		_, err := svc.SignUp(context.Background(), SignUpInput{
			Email:    "test@example.com",
			Username: "gopher",
			Password: "secret123",
		})

		if err == nil || err.Error() != "db is down" {
			t.Fatalf("SignUp() error = %v, want db is down", err)
		}
	})
}

func TestService_SignIn(t *testing.T) {
	t.Run("returns token pair", func(t *testing.T) {
		svc, _, _ := newTestService(t)
		_, err := svc.SignUp(context.Background(), SignUpInput{
			Email:    "test@example.com",
			Username: "gopher",
			Password: "secret123",
		})
		if err != nil {
			t.Fatalf("failed to prepare user: %v", err)
		}

		tokens, err := svc.SignIn(context.Background(), SignInInput{
			Email:    "test@example.com",
			Password: "secret123",
		})
		if err != nil {
			t.Fatalf("SignIn() error = %v", err)
		}

		if tokens.AccessToken == "" || tokens.RefreshToken == "" {
			t.Fatal("token pair contains empty tokens")
		}

		claims, err := svc.ParseAccessToken(tokens.AccessToken)
		if err != nil {
			t.Fatalf("ParseAccessToken() error = %v", err)
		}
		if claims.Username != "gopher" {
			t.Errorf("claims.Username = %q, want %q", claims.Username, "gopher")
		}
	})

	t.Run("rejects unknown email", func(t *testing.T) {
		svc, _, _ := newTestService(t)

		_, err := svc.SignIn(context.Background(), SignInInput{
			Email:    "unknown@example.com",
			Password: "secret123",
		})

		if !errors.Is(err, user.ErrInvalidCredentials) {
			t.Fatalf("SignIn() error = %v, want %v", err, user.ErrInvalidCredentials)
		}
	})

	t.Run("rejects wrong password", func(t *testing.T) {
		svc, _, _ := newTestService(t)
		_, err := svc.SignUp(context.Background(), SignUpInput{
			Email:    "test@example.com",
			Username: "gopher",
			Password: "secret123",
		})
		if err != nil {
			t.Fatalf("failed to prepare user: %v", err)
		}

		_, err = svc.SignIn(context.Background(), SignInInput{
			Email:    "test@example.com",
			Password: "wrong-password",
		})

		if !errors.Is(err, user.ErrInvalidCredentials) {
			t.Fatalf("SignIn() error = %v, want %v", err, user.ErrInvalidCredentials)
		}
	})
}

func TestService_Refresh(t *testing.T) {
	prepare := func(t *testing.T) (*Service, *fakeSessionRepository, *domain_auth.TokenPair) {
		t.Helper()
		svc, _, sessions := newTestService(t)
		u, err := svc.SignUp(context.Background(), SignUpInput{
			Email:    "test@example.com",
			Username: "gopher",
			Password: "secret123",
		})
		if err != nil {
			t.Fatalf("failed to prepare user: %v", err)
		}

		tokens, err := svc.GenerateTokenPair(context.Background(), u.ID(), u.Username())
		if err != nil {
			t.Fatalf("failed to generate tokens: %v", err)
		}

		return svc, sessions, tokens
	}

	t.Run("rotates refresh token and replaces session", func(t *testing.T) {
		svc, sessions, tokens := prepare(t)

		newTokens, err := svc.Refresh(context.Background(), RefreshInput{RefreshToken: tokens.RefreshToken})
		if err != nil {
			t.Fatalf("Refresh() error = %v", err)
		}

		if newTokens.AccessToken == "" || newTokens.RefreshToken == "" {
			t.Fatal("token pair contains empty tokens")
		}
		if newTokens.RefreshToken == tokens.RefreshToken {
			t.Error("refresh token was not rotated")
		}
		if !sessions.deleted[tokens.RefreshToken] {
			t.Error("old session was not deleted")
		}
		if _, ok := sessions.sessions[newTokens.RefreshToken]; !ok {
			t.Error("new session was not created")
		}
	})

	t.Run("rejects empty token", func(t *testing.T) {
		svc, _, _ := newTestService(t)

		_, err := svc.Refresh(context.Background(), RefreshInput{})

		if !errors.Is(err, domain_auth.ErrInvalidToken) {
			t.Fatalf("Refresh() error = %v, want %v", err, domain_auth.ErrInvalidToken)
		}
	})

	t.Run("rejects malformed token", func(t *testing.T) {
		svc, _, _ := newTestService(t)

		_, err := svc.Refresh(context.Background(), RefreshInput{RefreshToken: "not-a-jwt"})

		if !errors.Is(err, domain_auth.ErrInvalidToken) {
			t.Fatalf("Refresh() error = %v, want %v", err, domain_auth.ErrInvalidToken)
		}
	})

	t.Run("rejects token without session", func(t *testing.T) {
		svc, sessions, tokens := prepare(t)
		delete(sessions.sessions, tokens.RefreshToken)

		_, err := svc.Refresh(context.Background(), RefreshInput{RefreshToken: tokens.RefreshToken})

		if !errors.Is(err, domain_auth.ErrSessionNotFound) {
			t.Fatalf("Refresh() error = %v, want %v", err, domain_auth.ErrSessionNotFound)
		}
	})

	t.Run("deletes expired session", func(t *testing.T) {
		svc, sessions, tokens := prepare(t)
		sessions.sessions[tokens.RefreshToken] = domain_auth.NewRefreshSession(
			uuid.New(),
			tokens.RefreshToken,
			time.Now().Add(-2*time.Hour),
			time.Now().Add(-time.Hour),
		)

		_, err := svc.Refresh(context.Background(), RefreshInput{RefreshToken: tokens.RefreshToken})

		if !errors.Is(err, domain_auth.ErrInvalidToken) {
			t.Fatalf("Refresh() error = %v, want %v", err, domain_auth.ErrInvalidToken)
		}
		if !sessions.deleted[tokens.RefreshToken] {
			t.Error("expired session was not deleted")
		}
	})
}

func TestService_Logout(t *testing.T) {
	t.Run("deletes session", func(t *testing.T) {
		svc, sessions, tokens := func() (*Service, *fakeSessionRepository, *domain_auth.TokenPair) {
			svc, _, sessions := newTestService(t)
			u, _ := svc.SignUp(context.Background(), SignUpInput{
				Email:    "test@example.com",
				Username: "gopher",
				Password: "secret123",
			})
			tokens, _ := svc.GenerateTokenPair(context.Background(), u.ID(), u.Username())
			return svc, sessions, tokens
		}()

		if err := svc.Logout(context.Background(), LogoutInput{RefreshToken: tokens.RefreshToken}); err != nil {
			t.Fatalf("Logout() error = %v", err)
		}

		if !sessions.deleted[tokens.RefreshToken] {
			t.Error("session was not deleted")
		}
	})

	t.Run("rejects empty token", func(t *testing.T) {
		svc, _, _ := newTestService(t)

		err := svc.Logout(context.Background(), LogoutInput{})

		if !errors.Is(err, domain_auth.ErrInvalidToken) {
			t.Fatalf("Logout() error = %v, want %v", err, domain_auth.ErrInvalidToken)
		}
	})
}

func TestService_ValidateRefreshToken(t *testing.T) {
	prepare := func(t *testing.T) (*Service, *fakeSessionRepository, string) {
		t.Helper()
		svc, _, sessions := newTestService(t)
		u, _ := svc.SignUp(context.Background(), SignUpInput{
			Email:    "test@example.com",
			Username: "gopher",
			Password: "secret123",
		})
		tokens, _ := svc.GenerateTokenPair(context.Background(), u.ID(), u.Username())
		return svc, sessions, tokens.RefreshToken
	}

	t.Run("accepts valid token", func(t *testing.T) {
		svc, _, token := prepare(t)

		if err := svc.ValidateRefreshToken(context.Background(), token); err != nil {
			t.Fatalf("ValidateRefreshToken() error = %v", err)
		}
	})

	t.Run("rejects malformed token", func(t *testing.T) {
		svc, _, _ := prepare(t)

		err := svc.ValidateRefreshToken(context.Background(), "not-a-jwt")

		if !errors.Is(err, domain_auth.ErrInvalidToken) {
			t.Fatalf("ValidateRefreshToken() error = %v, want %v", err, domain_auth.ErrInvalidToken)
		}
	})

	t.Run("rejects missing session", func(t *testing.T) {
		svc, sessions, token := prepare(t)
		delete(sessions.sessions, token)

		err := svc.ValidateRefreshToken(context.Background(), token)

		if !errors.Is(err, domain_auth.ErrSessionNotFound) {
			t.Fatalf("ValidateRefreshToken() error = %v, want %v", err, domain_auth.ErrSessionNotFound)
		}
	})
}

func TestService_ParseAccessToken(t *testing.T) {
	svc, _, _ := newTestService(t)
	u, _ := svc.SignUp(context.Background(), SignUpInput{
		Email:    "test@example.com",
		Username: "gopher",
		Password: "secret123",
	})
	tokens, err := svc.GenerateTokenPair(context.Background(), u.ID(), u.Username())
	if err != nil {
		t.Fatalf("failed to generate tokens: %v", err)
	}

	t.Run("parses access token", func(t *testing.T) {
		claims, err := svc.ParseAccessToken(tokens.AccessToken)
		if err != nil {
			t.Fatalf("ParseAccessToken() error = %v", err)
		}
		if claims.ID != u.ID() {
			t.Errorf("claims.ID = %v, want %v", claims.ID, u.ID())
		}
	})

	t.Run("does not accept refresh token as access token", func(t *testing.T) {
		_, err := svc.ParseAccessToken(tokens.RefreshToken)
		if !errors.Is(err, domain_auth.ErrInvalidToken) {
			t.Fatalf("ParseAccessToken() error = %v, want %v", err, domain_auth.ErrInvalidToken)
		}
	})

	t.Run("does not accept garbage", func(t *testing.T) {
		_, err := svc.ParseAccessToken("garbage")
		if !errors.Is(err, domain_auth.ErrInvalidToken) {
			t.Fatalf("ParseAccessToken() error = %v, want %v", err, domain_auth.ErrInvalidToken)
		}
	})
}

func TestService_GenerateTokenPair_UniqueJTI(t *testing.T) {
	svc, _, _ := newTestService(t)
	u, err := svc.SignUp(context.Background(), SignUpInput{
		Email:    "test@example.com",
		Username: "gopher",
		Password: "secret123",
	})
	if err != nil {
		t.Fatalf("failed to prepare user: %v", err)
	}

	first, err := svc.GenerateTokenPair(context.Background(), u.ID(), u.Username())
	if err != nil {
		t.Fatalf("failed to generate first token pair: %v", err)
	}
	second, err := svc.GenerateTokenPair(context.Background(), u.ID(), u.Username())
	if err != nil {
		t.Fatalf("failed to generate second token pair: %v", err)
	}

	if first.AccessToken == second.AccessToken {
		t.Error("access tokens generated in the same second are identical")
	}
	if first.RefreshToken == second.RefreshToken {
		t.Error("refresh tokens generated in the same second are identical")
	}

	for name, tokenStr := range map[string]string{
		"access":  first.AccessToken,
		"refresh": first.RefreshToken,
	} {
		t.Run(name+" token has jti", func(t *testing.T) {
			token, _, err := jwt.NewParser().ParseUnverified(tokenStr, jwt.MapClaims{})
			if err != nil {
				t.Fatalf("failed to parse token: %v", err)
			}

			claims, ok := token.Claims.(jwt.MapClaims)
			if !ok {
				t.Fatalf("unexpected claims type: %T", token.Claims)
			}
			if jti, _ := claims["jti"].(string); jti == "" {
				t.Error("jti claim is missing or empty")
			}
		})
	}
}
