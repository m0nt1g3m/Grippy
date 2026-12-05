package todo

import (
	"context"
	"errors"
	"testing"

	domain_todo "Grippy/internal/domain/todo"
	"Grippy/internal/infrastructure/logging"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeRepository struct {
	items     map[uuid.UUID]*domain_todo.ToDo
	saveErr   error
	getErr    error
	listErr   error
	deleteErr error
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{items: make(map[uuid.UUID]*domain_todo.ToDo)}
}

func (r *fakeRepository) Save(_ context.Context, t *domain_todo.ToDo) (*domain_todo.ToDo, error) {
	if r.saveErr != nil {
		return nil, r.saveErr
	}
	r.items[t.ID()] = t
	return t, nil
}

func (r *fakeRepository) Get(_ context.Context, id uuid.UUID, userID uuid.UUID) (*domain_todo.ToDo, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	t, ok := r.items[id]
	if !ok || t.UserID() != userID {
		return nil, domain_todo.ErrToDoNotFound
	}
	return t, nil
}

func (r *fakeRepository) List(_ context.Context, userID uuid.UUID) ([]*domain_todo.ToDo, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	result := make([]*domain_todo.ToDo, 0)
	for _, t := range r.items {
		if t.UserID() == userID {
			result = append(result, t)
		}
	}
	return result, nil
}

func (r *fakeRepository) Delete(_ context.Context, id uuid.UUID, userID uuid.UUID) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	t, ok := r.items[id]
	if !ok || t.UserID() != userID {
		return domain_todo.ErrToDoNotFound
	}
	delete(r.items, id)
	return nil
}

func newTestService(t *testing.T) (*Service, *fakeRepository) {
	t.Helper()

	repo := newFakeRepository()
	logger := &logging.Logger{SugaredLogger: zap.NewNop().Sugar()}

	return NewService(repo, logger), repo
}

func TestService_Save(t *testing.T) {
	t.Run("saves valid todo", func(t *testing.T) {
		svc, repo := newTestService(t)
		userID := uuid.New()

		todo, err := svc.Save(context.Background(), CreateToDoInput{
			UserID:  userID,
			Title:   "Buy milk",
			Content: "Two liters",
		})
		if err != nil {
			t.Fatalf("Save() error = %v", err)
		}

		if todo.UserID() != userID {
			t.Errorf("UserID() = %v, want %v", todo.UserID(), userID)
		}
		if _, ok := repo.items[todo.ID()]; !ok {
			t.Error("todo was not saved to repository")
		}
	})

	t.Run("rejects empty title", func(t *testing.T) {
		svc, repo := newTestService(t)

		_, err := svc.Save(context.Background(), CreateToDoInput{
			UserID:  uuid.New(),
			Title:   "",
			Content: "Two liters",
		})

		if !errors.Is(err, domain_todo.ErrEmptyTitle) {
			t.Fatalf("Save() error = %v, want %v", err, domain_todo.ErrEmptyTitle)
		}
		if len(repo.items) != 0 {
			t.Error("invalid todo was saved to repository")
		}
	})

	t.Run("propagates repository error", func(t *testing.T) {
		svc, repo := newTestService(t)
		repo.saveErr = errors.New("db is down")

		_, err := svc.Save(context.Background(), CreateToDoInput{
			UserID:  uuid.New(),
			Title:   "Buy milk",
			Content: "Two liters",
		})

		if err == nil || err.Error() != "db is down" {
			t.Fatalf("Save() error = %v, want db is down", err)
		}
	})
}

func TestService_Get(t *testing.T) {
	svc, repo := newTestService(t)
	userID := uuid.New()
	saved, err := svc.Save(context.Background(), CreateToDoInput{
		UserID:  userID,
		Title:   "Buy milk",
		Content: "Two liters",
	})
	if err != nil {
		t.Fatalf("failed to prepare todo: %v", err)
	}

	t.Run("returns own todo", func(t *testing.T) {
		todo, err := svc.Get(context.Background(), saved.ID(), userID)
		if err != nil {
			t.Fatalf("Get() error = %v", err)
		}
		if todo.ID() != saved.ID() {
			t.Errorf("ID() = %v, want %v", todo.ID(), saved.ID())
		}
	})

	t.Run("does not return another user's todo", func(t *testing.T) {
		_, err := svc.Get(context.Background(), saved.ID(), uuid.New())
		if !errors.Is(err, domain_todo.ErrToDoNotFound) {
			t.Fatalf("Get() error = %v, want %v", err, domain_todo.ErrToDoNotFound)
		}
	})

	t.Run("returns not found for unknown id", func(t *testing.T) {
		_, err := svc.Get(context.Background(), uuid.New(), userID)
		if !errors.Is(err, domain_todo.ErrToDoNotFound) {
			t.Fatalf("Get() error = %v, want %v", err, domain_todo.ErrToDoNotFound)
		}
	})

	t.Run("propagates repository error", func(t *testing.T) {
		repo.getErr = errors.New("db is down")
		defer func() { repo.getErr = nil }()

		_, err := svc.Get(context.Background(), saved.ID(), userID)
		if err == nil || err.Error() != "db is down" {
			t.Fatalf("Get() error = %v, want db is down", err)
		}
	})
}

func TestService_List(t *testing.T) {
	svc, _ := newTestService(t)
	userID := uuid.New()
	otherUserID := uuid.New()

	for _, input := range []CreateToDoInput{
		{UserID: userID, Title: "First", Content: "First content"},
		{UserID: userID, Title: "Second", Content: "Second content"},
		{UserID: otherUserID, Title: "Other", Content: "Other content"},
	} {
		if _, err := svc.Save(context.Background(), input); err != nil {
			t.Fatalf("failed to prepare todo: %v", err)
		}
	}

	items, err := svc.List(context.Background(), userID)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(items) != 2 {
		t.Fatalf("List() returned %d items, want 2", len(items))
	}
	for _, item := range items {
		if item.UserID() != userID {
			t.Errorf("List() returned todo of another user: %v", item.UserID())
		}
	}
}

func TestService_Update(t *testing.T) {
	prepare := func(t *testing.T) (*Service, *fakeRepository, *domain_todo.ToDo) {
		t.Helper()
		svc, repo := newTestService(t)
		todo, err := svc.Save(context.Background(), CreateToDoInput{
			UserID:  uuid.New(),
			Title:   "Old title",
			Content: "Old content",
		})
		if err != nil {
			t.Fatalf("failed to prepare todo: %v", err)
		}
		return svc, repo, todo
	}

	t.Run("updates todo", func(t *testing.T) {
		svc, _, todo := prepare(t)

		updated, err := svc.Update(context.Background(), UpdateToDoInput{
			ID:          todo.ID(),
			UserID:      todo.UserID(),
			Title:       "New title",
			Content:     "New content",
			IsCompleted: true,
		})
		if err != nil {
			t.Fatalf("Update() error = %v", err)
		}

		if updated.Title() != "New title" {
			t.Errorf("Title() = %q, want %q", updated.Title(), "New title")
		}
		if !updated.IsCompleted() {
			t.Error("IsCompleted() = false, want true")
		}
	})

	t.Run("rejects empty title", func(t *testing.T) {
		svc, _, todo := prepare(t)

		_, err := svc.Update(context.Background(), UpdateToDoInput{
			ID:      todo.ID(),
			UserID:  todo.UserID(),
			Title:   "",
			Content: "New content",
		})

		if !errors.Is(err, domain_todo.ErrEmptyTitle) {
			t.Fatalf("Update() error = %v, want %v", err, domain_todo.ErrEmptyTitle)
		}
	})

	t.Run("returns not found for another user", func(t *testing.T) {
		svc, _, todo := prepare(t)

		_, err := svc.Update(context.Background(), UpdateToDoInput{
			ID:      todo.ID(),
			UserID:  uuid.New(),
			Title:   "New title",
			Content: "New content",
		})

		if !errors.Is(err, domain_todo.ErrToDoNotFound) {
			t.Fatalf("Update() error = %v, want %v", err, domain_todo.ErrToDoNotFound)
		}
	})
}

func TestService_Delete(t *testing.T) {
	t.Run("deletes own todo", func(t *testing.T) {
		svc, repo := newTestService(t)
		todo, err := svc.Save(context.Background(), CreateToDoInput{
			UserID:  uuid.New(),
			Title:   "Buy milk",
			Content: "Two liters",
		})
		if err != nil {
			t.Fatalf("failed to prepare todo: %v", err)
		}

		if err := svc.Delete(context.Background(), todo.ID(), todo.UserID()); err != nil {
			t.Fatalf("Delete() error = %v", err)
		}
		if _, ok := repo.items[todo.ID()]; ok {
			t.Error("todo was not deleted")
		}
	})

	t.Run("does not delete another user's todo", func(t *testing.T) {
		svc, repo := newTestService(t)
		todo, err := svc.Save(context.Background(), CreateToDoInput{
			UserID:  uuid.New(),
			Title:   "Buy milk",
			Content: "Two liters",
		})
		if err != nil {
			t.Fatalf("failed to prepare todo: %v", err)
		}

		err = svc.Delete(context.Background(), todo.ID(), uuid.New())
		if !errors.Is(err, domain_todo.ErrToDoNotFound) {
			t.Fatalf("Delete() error = %v, want %v", err, domain_todo.ErrToDoNotFound)
		}
		if _, ok := repo.items[todo.ID()]; !ok {
			t.Error("todo of another user was deleted")
		}
	})
}
