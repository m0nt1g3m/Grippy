package user

import (
	"errors"
	"strings"
	"testing"
)

func TestNewUser(t *testing.T) {
	tests := []struct {
		name         string
		email        string
		username     string
		passwordHash string
		wantErr      error
		wantEmail    string
		wantUsername string
	}{
		{
			name:         "valid user",
			email:        "test@example.com",
			username:     "gopher",
			passwordHash: "hashed-password",
			wantEmail:    "test@example.com",
			wantUsername: "gopher",
		},
		{
			name:         "normalizes email and username",
			email:        "  Test@Example.COM  ",
			username:     "  gopher  ",
			passwordHash: "hashed-password",
			wantEmail:    "test@example.com",
			wantUsername: "gopher",
		},
		{
			name:         "empty email",
			email:        "",
			username:     "gopher",
			passwordHash: "hashed-password",
			wantErr:      ErrInvalidEmail,
		},
		{
			name:         "invalid email without @",
			email:        "not-an-email",
			username:     "gopher",
			passwordHash: "hashed-password",
			wantErr:      ErrInvalidEmail,
		},
		{
			name:         "empty username",
			email:        "test@example.com",
			username:     "   ",
			passwordHash: "hashed-password",
			wantErr:      ErrEmptyUsername,
		},
		{
			name:         "username too long",
			email:        "test@example.com",
			username:     strings.Repeat("a", 51),
			passwordHash: "hashed-password",
			wantErr:      ErrEmptyUsername,
		},
		{
			name:         "password hash too short",
			email:        "test@example.com",
			username:     "gopher",
			passwordHash: "12345",
			wantErr:      ErrWeakPassword,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := NewUser(tt.email, tt.username, tt.passwordHash)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewUser() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				if u != nil {
					t.Fatalf("NewUser() returned user on error: %+v", u)
				}
				return
			}

			if u.Email() != tt.wantEmail {
				t.Errorf("Email() = %q, want %q", u.Email(), tt.wantEmail)
			}
			if u.Username() != tt.wantUsername {
				t.Errorf("Username() = %q, want %q", u.Username(), tt.wantUsername)
			}
			if u.ID().String() == "" {
				t.Error("ID() is empty")
			}
			if u.CreatedAt().IsZero() || u.UpdatedAt().IsZero() {
				t.Error("timestamps are not set")
			}
		})
	}
}

func TestUser_UpdateProfile(t *testing.T) {
	newUser := func(t *testing.T) *User {
		t.Helper()
		u, err := NewUser("old@example.com", "old-name", "hashed-password")
		if err != nil {
			t.Fatalf("failed to create user: %v", err)
		}
		return u
	}

	tests := []struct {
		name         string
		email        string
		username     string
		wantErr      error
		wantEmail    string
		wantUsername string
	}{
		{
			name:         "valid update",
			email:        " New@Example.com ",
			username:     " new-name ",
			wantEmail:    "new@example.com",
			wantUsername: "new-name",
		},
		{
			name:     "empty email",
			email:    "   ",
			username: "new-name",
			wantErr:  ErrEmptyEmail,
		},
		{
			name:     "invalid email",
			email:    "invalid",
			username: "new-name",
			wantErr:  ErrInvalidEmail,
		},
		{
			name:     "empty username",
			email:    "new@example.com",
			username: "   ",
			wantErr:  ErrEmptyUsername,
		},
		{
			name:     "username too long",
			email:    "new@example.com",
			username: strings.Repeat("a", 51),
			wantErr:  ErrUsernameTooLong,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := newUser(t)

			err := u.UpdateProfile(tt.email, tt.username)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdateProfile() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				if u.Email() != "old@example.com" || u.Username() != "old-name" {
					t.Errorf("user was modified on error: email=%q username=%q", u.Email(), u.Username())
				}
				return
			}

			if u.Email() != tt.wantEmail {
				t.Errorf("Email() = %q, want %q", u.Email(), tt.wantEmail)
			}
			if u.Username() != tt.wantUsername {
				t.Errorf("Username() = %q, want %q", u.Username(), tt.wantUsername)
			}
		})
	}
}

func TestUser_UpdateAvatar(t *testing.T) {
	u, err := NewUser("test@example.com", "gopher", "hashed-password")
	if err != nil {
		t.Fatalf("failed to create user: %v", err)
	}

	u.UpdateAvatar("  https://cdn.example.com/avatar.png  ")

	if got := u.AvatarURL(); got != "https://cdn.example.com/avatar.png" {
		t.Errorf("AvatarURL() = %q, want %q", got, "https://cdn.example.com/avatar.png")
	}
}
