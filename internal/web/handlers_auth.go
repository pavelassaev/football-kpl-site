package web

import (
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

func safeNext(r *http.Request) string {
	next := r.URL.Query().Get("next")
	if next == "" {
		next = r.FormValue("next")
	}
	if strings.HasPrefix(next, "/") && !strings.HasPrefix(next, "//") {
		return next
	}
	return "/"
}

func (s *Server) handleLoginForm(w http.ResponseWriter, r *http.Request) {
	if currentUser(r) != nil {
		http.Redirect(w, r, "/account", http.StatusSeeOther)
		return
	}
	s.render(w, r, "login", &PageData{
		Title: "Вход",
		Data:  map[string]any{"Next": r.URL.Query().Get("next")},
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	pass := r.FormValue("password")
	next := safeNext(r)

	fail := func() {
		s.render(w, r, "login", &PageData{
			Title: "Вход",
			Err:   "Неверный e-mail или пароль.",
			Data:  map[string]any{"Email": email, "Next": next},
		})
	}

	u, err := s.st.UserByEmail(email)
	if err != nil {
		fail()
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(pass)) != nil {
		fail()
		return
	}
	s.setSession(w, u.ID)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (s *Server) handleRegisterForm(w http.ResponseWriter, r *http.Request) {
	if currentUser(r) != nil {
		http.Redirect(w, r, "/account", http.StatusSeeOther)
		return
	}
	s.render(w, r, "register", &PageData{
		Title: "Регистрация",
		Data:  map[string]any{"Next": r.URL.Query().Get("next")},
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	name := strings.TrimSpace(r.FormValue("name"))
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	pass := r.FormValue("password")
	next := safeNext(r)

	show := func(msg string) {
		s.render(w, r, "register", &PageData{
			Title: "Регистрация",
			Err:   msg,
			Data:  map[string]any{"Name": name, "Email": email, "Next": next},
		})
	}

	switch {
	case name == "":
		show("Укажите имя.")
		return
	case !strings.Contains(email, "@"):
		show("Укажите корректный e-mail.")
		return
	case len(pass) < 6:
		show("Пароль должен содержать минимум 6 символов.")
		return
	}
	if _, err := s.st.UserByEmail(email); err == nil {
		show("Пользователь с таким e-mail уже существует.")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		show("Не удалось создать аккаунт. Попробуйте ещё раз.")
		return
	}
	u, err := s.st.CreateUser(email, name, string(hash))
	if err != nil {
		show("Не удалось создать аккаунт. Попробуйте ещё раз.")
		return
	}
	s.setSession(w, u.ID)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.clearSession(w, r)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
