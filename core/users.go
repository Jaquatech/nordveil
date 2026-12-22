package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Jaquatech/nordveil/internal/web"
	"golang.org/x/crypto/bcrypt"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{3,64}$`)

// UserInfo is a user as the admin API shows it. The password hash is never shown.
type UserInfo struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

// cleanDisplayName trims a display name and checks its length. Empty is allowed.
func cleanDisplayName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 100 || strings.ContainsRune(name, 0) {
		return "", errors.New("name must be at most 100 characters")
	}
	return name, nil
}

// checkUsername checks the username rule. The error names the rule.
func checkUsername(name string) error {
	if !usernamePattern.MatchString(name) {
		return errors.New("username must be 3 to 64 characters: letters, digits, '.', '_' and '-'")
	}
	return nil
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.auth.ListUsers(r.Context())
	if err != nil {
		fail(w, "list users", err)
		return
	}
	if users == nil {
		users = []UserInfo{}
	}
	web.JSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Name     string `json:"name"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := checkUsername(in.Username); err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	name, err := cleanDisplayName(in.Name)
	if err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := checkPassword(in.Password); err != nil {
		web.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if !validRole(in.Role) {
		web.Error(w, http.StatusBadRequest, "role must be admin, reporter or viewer")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcryptCost)
	if err != nil {
		fail(w, "hash password", err)
		return
	}
	u, err := s.auth.CreateUser(r.Context(), in.Username, name, string(hash), in.Role)
	if errors.Is(err, errUsernameTaken) {
		web.Error(w, http.StatusConflict, "a user with this username exists")
		return
	}
	if err != nil {
		fail(w, "create user", err)
		return
	}
	web.JSON(w, http.StatusCreated, u)
}

// updateUser changes the role and/or password of a user. Either field may be left out, but not both.
// Changing either removes the user's sessions.
func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such user")
		return
	}
	var in struct {
		Name     *string `json:"name"`
		Role     *string `json:"role"`
		Password *string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
		web.Error(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if in.Name == nil && in.Role == nil && in.Password == nil {
		web.Error(w, http.StatusBadRequest, "give a name, role or password to change")
		return
	}
	var change userChange
	if in.Name != nil {
		name, err := cleanDisplayName(*in.Name)
		if err != nil {
			web.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		change.name = &name
	}
	if in.Role != nil {
		if !validRole(*in.Role) {
			web.Error(w, http.StatusBadRequest, "role must be admin, reporter or viewer")
			return
		}
		change.role = *in.Role
	}
	if in.Password != nil {
		if err := checkPassword(*in.Password); err != nil {
			web.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(*in.Password), bcryptCost)
		if err != nil {
			fail(w, "hash password", err)
			return
		}
		change.passwordHash = string(hash)
	}
	u, found, err := s.auth.UpdateUser(r.Context(), id, change)
	if errors.Is(err, errLastAdmin) {
		web.Error(w, http.StatusConflict, errLastAdmin.Error())
		return
	}
	if err != nil {
		fail(w, "update user", err)
		return
	}
	if !found {
		web.Error(w, http.StatusNotFound, "no such user")
		return
	}
	web.JSON(w, http.StatusOK, u)
}

// deleteUser removes a user and their sessions. A signed-in user cannot delete their own account, and the last
// administrator cannot be deleted. The check is made by the store, in one transaction.
func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		web.Error(w, http.StatusNotFound, "no such user")
		return
	}
	if who := identityOf(r); who.UserID != 0 && who.UserID == id {
		web.Error(w, http.StatusConflict, "you cannot delete your own account")
		return
	}
	found, err := s.auth.DeleteUser(r.Context(), id)
	if errors.Is(err, errLastAdmin) {
		web.Error(w, http.StatusConflict, errLastAdmin.Error())
		return
	}
	if err != nil {
		fail(w, "delete user", err)
		return
	}
	if !found {
		web.Error(w, http.StatusNotFound, "no such user")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
