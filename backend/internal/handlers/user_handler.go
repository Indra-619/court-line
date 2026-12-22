package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Indra-619/court-line/backend/internal/domain/entity"
	"github.com/Indra-619/court-line/backend/internal/domain/repository"
)

// UserHandler serves the admin user-management endpoints. Every route that
// reaches it must sit behind AuthMiddleware and AdminMiddleware.
type UserHandler struct {
	users repository.UserRepository
}

// NewUserHandler builds a UserHandler.
func NewUserHandler(users repository.UserRepository) *UserHandler {
	return &UserHandler{users: users}
}

// userView is what the admin screen needs; the Google ID stays private.
type userView struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
	Role  string `json:"role"`
	// Pending marks a user added by an admin who has not signed in yet.
	Pending bool `json:"pending"`
}

func toUserView(u *entity.User) userView {
	return userView{ID: u.ID, Email: u.Email, Name: u.Name, Role: u.Role, Pending: u.GoogleID == ""}
}

func validRole(role string) bool { return role == "admin" || role == "user" }

// ListUsers returns users, paginated.
// GET /api/admin/users
func (h *UserHandler) ListUsers(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	limit, offset := listPagination(c)
	users, err := h.users.FindAll(ctx, repository.Page{Limit: limit, Offset: offset})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch users"})
		return
	}
	views := make([]userView, 0, len(users))
	for _, u := range users {
		views = append(views, toUserView(u))
	}
	c.JSON(http.StatusOK, gin.H{"data": views})
}

// CreateUser registers an email ahead of its first Google sign-in, so it
// already has the chosen role when the person signs in.
// POST /api/admin/users
func (h *UserHandler) CreateUser(c *gin.Context) {
	var input struct {
		Email string `json:"email"`
		Name  string `json:"name"`
		Role  string `json:"role"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user payload"})
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if parsed, err := mail.ParseAddress(email); err != nil || parsed.Address != email || len(email) > 254 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid email address"})
		return
	}
	if !validRole(input.Role) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "role must be admin or user"})
		return
	}
	name := strings.TrimSpace(input.Name)
	if len([]rune(name)) > maxNameLength {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Name must be 100 characters or fewer"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	_, err := h.users.FindByEmail(ctx, email)
	if err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "That email is already registered; change its role in the list"})
		return
	}
	if !errors.Is(err, repository.ErrNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add user"})
		return
	}

	now := time.Now()
	user := &entity.User{Email: email, Name: name, Role: input.Role, CreatedAt: now, UpdatedAt: now}
	if err := h.users.Create(ctx, user); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to add user"})
		return
	}
	auditAdmin(c, "user.create:"+user.Role, user.ID)
	c.JSON(http.StatusCreated, gin.H{"data": toUserView(user)})
}

// UpdateUserRole promotes or demotes a user. Admins cannot change their own
// role, which keeps the last admin from locking everyone out.
// PATCH /api/admin/users/:id/role
func (h *UserHandler) UpdateUserRole(c *gin.Context) {
	id := c.Param("id")
	if _, err := parseHexID(id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}
	var input struct {
		Role string `json:"role"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || !validRole(input.Role) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "role must be admin or user"})
		return
	}
	if actor, ok := userIDHex(c); !ok || actor == id {
		c.JSON(http.StatusConflict, gin.H{"error": "You cannot change your own role"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	user, err := h.users.FindByID(ctx, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}
	user.Role = input.Role
	user.UpdatedAt = time.Now()
	if err := h.users.Update(ctx, user); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update role"})
		return
	}
	auditAdmin(c, "user.role:"+input.Role, id)
	c.JSON(http.StatusOK, gin.H{"data": toUserView(user)})
}
