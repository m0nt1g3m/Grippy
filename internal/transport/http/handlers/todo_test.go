package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	app_todo "Grippy/internal/application/todo"
	domain_auth "Grippy/internal/domain/auth"
	domain_todo "Grippy/internal/domain/todo"
	"Grippy/internal/infrastructure/logging"
	"Grippy/internal/transport/http/dto"
	"Grippy/internal/transport/http/middlewares"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

type fakeToDoRepository struct {
	items map[uuid.UUID]*domain_todo.ToDo
}

func newFakeToDoRepository() *fakeToDoRepository {
	return &fakeToDoRepository{items: make(map[uuid.UUID]*domain_todo.ToDo)}
}

func (r *fakeToDoRepository) Save(_ context.Context, todo *domain_todo.ToDo) (*domain_todo.ToDo, error) {
	r.items[todo.ID()] = todo
	return todo, nil
}

func (r *fakeToDoRepository) Get(_ context.Context, id uuid.UUID, userID uuid.UUID) (*domain_todo.ToDo, error) {
	todo, ok := r.items[id]
	if !ok || todo.UserID() != userID {
		return nil, domain_todo.ErrToDoNotFound
	}
	return todo, nil
}

func (r *fakeToDoRepository) List(_ context.Context, userID uuid.UUID) ([]*domain_todo.ToDo, error) {
	result := make([]*domain_todo.ToDo, 0)
	for _, todo := range r.items {
		if todo.UserID() == userID {
			result = append(result, todo)
		}
	}
	return result, nil
}

func (r *fakeToDoRepository) Delete(_ context.Context, id uuid.UUID, userID uuid.UUID) error {
	todo, ok := r.items[id]
	if !ok || todo.UserID() != userID {
		return domain_todo.ErrToDoNotFound
	}
	delete(r.items, id)
	return nil
}

func newTestToDoHandler(t *testing.T) (*ToDoHandler, *fakeToDoRepository) {
	t.Helper()

	repo := newFakeToDoRepository()
	logger := &logging.Logger{SugaredLogger: zap.NewNop().Sugar()}
	service := app_todo.NewService(repo, logger)

	return NewToDoHandler(service, logger), repo
}

func authenticatedRequest(method, target, body string, userID uuid.UUID) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	ctx := context.WithValue(req.Context(), middlewares.UserKey, &domain_auth.Claims{
		ID:       userID,
		Username: "gopher",
	})
	return req.WithContext(ctx)
}

func TestToDoHandler_Create(t *testing.T) {
	t.Run("creates todo", func(t *testing.T) {
		handler, repo := newTestToDoHandler(t)
		userID := uuid.New()

		req := authenticatedRequest(http.MethodPost, "/add", `{"title":"Buy milk","content":"Two liters"}`, userID)
		rec := httptest.NewRecorder()

		handler.Create(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusCreated, rec.Body.String())
		}

		var resp dto.ToDoResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.Title != "Buy milk" || resp.UserID != userID {
			t.Errorf("unexpected response: %+v", resp)
		}
		if _, ok := repo.items[resp.ID]; !ok {
			t.Error("todo was not saved")
		}
	})

	t.Run("rejects unauthenticated request", func(t *testing.T) {
		handler, _ := newTestToDoHandler(t)

		req := httptest.NewRequest(http.MethodPost, "/add", strings.NewReader(`{"title":"Buy milk","content":"Two liters"}`))
		rec := httptest.NewRecorder()

		handler.Create(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})

	t.Run("rejects invalid body", func(t *testing.T) {
		handler, _ := newTestToDoHandler(t)

		req := authenticatedRequest(http.MethodPost, "/add", `{`, uuid.New())
		rec := httptest.NewRecorder()

		handler.Create(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("rejects empty title", func(t *testing.T) {
		handler, _ := newTestToDoHandler(t)

		req := authenticatedRequest(http.MethodPost, "/add", `{"title":"","content":"Two liters"}`, uuid.New())
		rec := httptest.NewRecorder()

		handler.Create(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
		}
	})
}

func TestToDoHandler_Get(t *testing.T) {
	handler, repo := newTestToDoHandler(t)
	userID := uuid.New()
	saved, err := domain_todo.NewTodo(userID, "Buy milk", "Two liters")
	if err != nil {
		t.Fatalf("failed to create todo: %v", err)
	}
	repo.items[saved.ID()] = saved

	t.Run("returns todo", func(t *testing.T) {
		req := authenticatedRequest(http.MethodGet, "/get?id="+saved.ID().String(), "", userID)
		rec := httptest.NewRecorder()

		handler.Get(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
		}
	})

	t.Run("rejects missing id", func(t *testing.T) {
		req := authenticatedRequest(http.MethodGet, "/get", "", userID)
		rec := httptest.NewRecorder()

		handler.Get(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("rejects invalid id", func(t *testing.T) {
		req := authenticatedRequest(http.MethodGet, "/get?id=not-a-uuid", "", userID)
		rec := httptest.NewRecorder()

		handler.Get(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("returns not found", func(t *testing.T) {
		req := authenticatedRequest(http.MethodGet, "/get?id="+uuid.NewString(), "", userID)
		rec := httptest.NewRecorder()

		handler.Get(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("does not return another user's todo", func(t *testing.T) {
		req := authenticatedRequest(http.MethodGet, "/get?id="+saved.ID().String(), "", uuid.New())
		rec := httptest.NewRecorder()

		handler.Get(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}

func TestToDoHandler_List(t *testing.T) {
	handler, repo := newTestToDoHandler(t)
	userID := uuid.New()

	for _, title := range []string{"First", "Second"} {
		todo, err := domain_todo.NewTodo(userID, title, title+" content")
		if err != nil {
			t.Fatalf("failed to create todo: %v", err)
		}
		repo.items[todo.ID()] = todo
	}

	otherUserTodo, err := domain_todo.NewTodo(uuid.New(), "Other", "Other content")
	if err != nil {
		t.Fatalf("failed to create todo: %v", err)
	}
	repo.items[otherUserTodo.ID()] = otherUserTodo

	req := authenticatedRequest(http.MethodGet, "/list", "", userID)
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var resp []dto.ToDoResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if len(resp) != 2 {
		t.Fatalf("got %d todos, want 2", len(resp))
	}
}

func TestToDoHandler_Update(t *testing.T) {
	handler, repo := newTestToDoHandler(t)
	userID := uuid.New()
	todo, err := domain_todo.NewTodo(userID, "Old title", "Old content")
	if err != nil {
		t.Fatalf("failed to create todo: %v", err)
	}
	repo.items[todo.ID()] = todo

	t.Run("updates todo", func(t *testing.T) {
		req := authenticatedRequest(
			http.MethodPut,
			"/update?id="+todo.ID().String(),
			`{"title":"New title","content":"New content","is_completed":true}`,
			userID,
		)
		rec := httptest.NewRecorder()

		handler.Update(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
		}

		var resp dto.ToDoResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if resp.Title != "New title" || !resp.IsCompleted {
			t.Errorf("unexpected response: %+v", resp)
		}
	})

	t.Run("rejects invalid body", func(t *testing.T) {
		req := authenticatedRequest(http.MethodPut, "/update?id="+todo.ID().String(), `{`, userID)
		rec := httptest.NewRecorder()

		handler.Update(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("returns not found for another user", func(t *testing.T) {
		req := authenticatedRequest(
			http.MethodPut,
			"/update?id="+todo.ID().String(),
			`{"title":"New title","content":"New content"}`,
			uuid.New(),
		)
		rec := httptest.NewRecorder()

		handler.Update(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}

func TestToDoHandler_Delete(t *testing.T) {
	t.Run("deletes todo", func(t *testing.T) {
		handler, repo := newTestToDoHandler(t)
		userID := uuid.New()
		todo, err := domain_todo.NewTodo(userID, "Buy milk", "Two liters")
		if err != nil {
			t.Fatalf("failed to create todo: %v", err)
		}
		repo.items[todo.ID()] = todo

		req := authenticatedRequest(http.MethodDelete, "/delete?id="+todo.ID().String(), "", userID)
		rec := httptest.NewRecorder()

		handler.Delete(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
		}
		if _, ok := repo.items[todo.ID()]; ok {
			t.Error("todo was not deleted")
		}
	})

	t.Run("returns not found for unknown todo", func(t *testing.T) {
		handler, _ := newTestToDoHandler(t)

		req := authenticatedRequest(http.MethodDelete, "/delete?id="+uuid.NewString(), "", uuid.New())
		rec := httptest.NewRecorder()

		handler.Delete(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}
