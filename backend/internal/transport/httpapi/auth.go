package httpapi

import (
	"net/http"
	"strings"

	"eclat/internal/domain"
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userDTO struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

func toUserDTO(u *domain.User) userDTO {
	return userDTO{ID: u.ID, Email: u.Email, Role: string(u.Role)}
}

func tooManyRequests(w http.ResponseWriter) {
	writeErrorBody(w, http.StatusTooManyRequests, "rate_limited", "Слишком много попыток, попробуйте позже")
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	if !s.authByIP.allow(clientIP(r)) {
		tooManyRequests(w)
		return
	}
	var in credentials
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	guest, _ := s.currentUser(r)
	u, token, err := s.auth.Register(r.Context(), in.Email, in.Password, guest)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.setSessionCookie(w, token)
	writeJSON(w, http.StatusCreated, toUserDTO(u))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.authByIP.allow(clientIP(r)) {
		tooManyRequests(w)
		return
	}
	var in credentials
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	// Лимит на аккаунт не обойти сменой IP-адресов.
	emailKey := strings.ToLower(strings.TrimSpace(in.Email))
	if len(emailKey) > 254 {
		emailKey = emailKey[:254]
	}
	if !s.loginByEmail.allow(emailKey) {
		tooManyRequests(w)
		return
	}
	guest, _ := s.currentUser(r)
	u, token, err := s.auth.Login(r.Context(), in.Email, in.Password, guest)
	if err != nil {
		writeError(w, r, err)
		return
	}
	s.setSessionCookie(w, token)
	writeJSON(w, http.StatusOK, toUserDTO(u))
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := s.auth.Logout(r.Context(), c.Value); err != nil {
			writeError(w, r, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

// me для гостя отвечает 401, как и без сессии: аккаунта, в который можно войти, у него нет.
func (s *Server) me(w http.ResponseWriter, r *http.Request, u *domain.User) {
	if u.IsGuest() {
		writeError(w, r, domain.ErrUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(u))
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(s.auth.SessionTTL().Seconds()),
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}
