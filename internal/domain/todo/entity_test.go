package todo

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestNewTodo(t *testing.T) {
	userID := uuid.New()

	tests := []struct {
		name    string
		userID  uuid.UUID
		title   string
		content string
		wantErr error
	}{
		{
			name:    "valid todo",
			userID:  userID,
			title:   "Buy milk",
			content: "Two liters",
		},
		{
			name:    "empty title",
			userID:  userID,
			title:   "",
			content: "Two liters",
			wantErr: ErrEmptyTitle,
		},
		{
			name:    "empty content",
			userID:  userID,
			title:   "Buy milk",
			content: "",
			wantErr: ErrEmptyContent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			todo, err := NewTodo(tt.userID, tt.title, tt.content)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewTodo() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}

			if todo.ID() == uuid.Nil {
				t.Error("ID() is nil")
			}
			if todo.UserID() != tt.userID {
				t.Errorf("UserID() = %v, want %v", todo.UserID(), tt.userID)
			}
			if todo.Title() != tt.title {
				t.Errorf("Title() = %q, want %q", todo.Title(), tt.title)
			}
			if todo.Content() != tt.content {
				t.Errorf("Content() = %q, want %q", todo.Content(), tt.content)
			}
			if todo.IsCompleted() {
				t.Error("new todo must not be completed")
			}
		})
	}
}

func TestToDo_Update(t *testing.T) {
	newTodo := func(t *testing.T) *ToDo {
		t.Helper()
		todo, err := NewTodo(uuid.New(), "Old title", "Old content")
		if err != nil {
			t.Fatalf("failed to create todo: %v", err)
		}
		return todo
	}

	tests := []struct {
		name        string
		title       string
		content     string
		isCompleted bool
		wantErr     error
	}{
		{
			name:        "valid update",
			title:       "New title",
			content:     "New content",
			isCompleted: true,
		},
		{
			name:    "empty title",
			content: "New content",
			wantErr: ErrEmptyTitle,
		},
		{
			name:    "empty content",
			title:   "New title",
			wantErr: ErrEmptyContent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			todo := newTodo(t)

			err := todo.Update(tt.title, tt.content, tt.isCompleted)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Update() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				if todo.Title() != "Old title" || todo.Content() != "Old content" {
					t.Errorf("todo was modified on error: title=%q content=%q", todo.Title(), todo.Content())
				}
				return
			}

			if todo.Title() != tt.title {
				t.Errorf("Title() = %q, want %q", todo.Title(), tt.title)
			}
			if todo.Content() != tt.content {
				t.Errorf("Content() = %q, want %q", todo.Content(), tt.content)
			}
			if todo.IsCompleted() != tt.isCompleted {
				t.Errorf("IsCompleted() = %v, want %v", todo.IsCompleted(), tt.isCompleted)
			}
		})
	}
}
