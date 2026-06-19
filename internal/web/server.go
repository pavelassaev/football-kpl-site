package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"qpl/internal/store"
)

// Server держит зависимости приложения.
type Server struct {
	st         *store.Store
	tmpls      map[string]*tmpl
	static     fs.FS
	sessions   *sessionStore
	uploadsDir string // папка на диске для загруженных файлов
	chat       *chatStore // память диалогов помощника
	geminiKey  string     // ключ Google Gemini (если задан — включается режим LLM)
}

type tmpl struct {
	t    *template.Template
	base string
}

// ctxKey — ключ контекста для текущего пользователя.
type ctxKey int

const userKey ctxKey = 1

// New создаёт сервер, разбирает шаблоны и настраивает сессии.
// uploadsDir — папка на диске для загружаемых файлов (фото новостей).
func New(st *store.Store, templatesFS, staticFS fs.FS, uploadsDir string) (*Server, error) {
	s := &Server{
		st:         st,
		static:     staticFS,
		sessions:   newSessionStore(),
		uploadsDir: uploadsDir,
		chat:       newChatStore(),
		geminiKey:  strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
	}
	if err := s.parseTemplates(templatesFS); err != nil {
		return nil, err
	}
	return s, nil
}

// ---------- Шаблоны ----------

func (s *Server) parseTemplates(fsys fs.FS) error {
	pages, err := fs.Glob(fsys, "*.html")
	if err != nil {
		return err
	}
	s.tmpls = map[string]*tmpl{}
	for _, p := range pages {
		name := strings.TrimSuffix(p, ".html")
		if name == "base" || name == "admin_base" {
			continue
		}
		base := "base.html"
		baseName := "base"
		if strings.HasPrefix(name, "admin") {
			base = "admin_base.html"
			baseName = "adminbase"
		}
		t := template.New("").Funcs(funcMap())
		t, err = t.ParseFS(fsys, base, p)
		if err != nil {
			return fmt.Errorf("шаблон %s: %w", p, err)
		}
		s.tmpls[name] = &tmpl{t: t, base: baseName}
	}
	return nil
}

// PageData — данные, передаваемые в каждый шаблон.
type PageData struct {
	Title  string
	Active string
	Lang   string
	User   *store.User
	Flash  string
	Err    string
	Data   any
}

// T переводит строку по ключу на текущий язык страницы.
// В шаблонах вызывается как {{$.T "nav.home"}}.
func (pd *PageData) T(key string) string { return translate(pd.Lang, key) }

func (s *Server) render(w http.ResponseWriter, r *http.Request, page string, pd *PageData) {
	t, ok := s.tmpls[page]
	if !ok {
		http.Error(w, "шаблон не найден: "+page, http.StatusInternalServerError)
		return
	}
	if pd.User == nil {
		pd.User = currentUser(r)
	}
	if pd.Lang == "" {
		pd.Lang = currentLang(r)
	}
	var buf bytes.Buffer
	if err := t.t.ExecuteTemplate(&buf, t.base, pd); err != nil {
		log.Printf("ошибка рендера %s: %v", page, err)
		http.Error(w, "ошибка отрисовки страницы", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	buf.WriteTo(w)
}

// ---------- Маршруты ----------

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	// статика
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(s.static))))

	// переключение языка интерфейса
	mux.HandleFunc("GET /lang/{code}", s.handleSetLang)

	// виртуальный помощник «Дос»
	mux.HandleFunc("POST /assistant", s.handleAssistant)

	// загруженные файлы (фото новостей) — с диска
	mux.Handle("GET /uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir(s.uploadsDir))))

	// публичные страницы
	mux.HandleFunc("GET /{$}", s.handleHome)
	mux.HandleFunc("GET /standings", s.handleStandings)
	mux.HandleFunc("GET /matches", s.handleMatches)
	mux.HandleFunc("GET /matches/{id}", s.handleMatch)
	mux.HandleFunc("GET /clubs", s.handleClubs)
	mux.HandleFunc("GET /clubs/{slug}", s.handleClub)
	mux.HandleFunc("GET /scorers", s.handleScorers)
	mux.HandleFunc("GET /news", s.handleNews)
	mux.HandleFunc("GET /news/{slug}", s.handleArticle)

	// авторизация
	mux.HandleFunc("GET /login", s.handleLoginForm)
	mux.HandleFunc("POST /login", s.handleLogin)
	mux.HandleFunc("GET /register", s.handleRegisterForm)
	mux.HandleFunc("POST /register", s.handleRegister)
	mux.HandleFunc("POST /logout", s.handleLogout)

	// билеты (требуют входа на этапе оплаты)
	mux.HandleFunc("GET /tickets", s.handleTickets)
	mux.HandleFunc("GET /tickets/{id}", s.handleTicketMatch)
	mux.HandleFunc("POST /checkout", s.handleCheckoutForm)
	mux.HandleFunc("POST /checkout/pay", s.requireUser(s.handlePay))
	mux.HandleFunc("GET /account", s.requireUser(s.handleAccount))
	mux.HandleFunc("GET /account/orders/{code}", s.requireUser(s.handleOrderTicket))

	// админка
	mux.HandleFunc("GET /admin", s.requireAdmin(s.handleAdminDashboard))
	mux.HandleFunc("GET /admin/teams", s.requireAdmin(s.handleAdminTeams))
	mux.HandleFunc("GET /admin/teams/new", s.requireAdmin(s.handleAdminTeamForm))
	mux.HandleFunc("GET /admin/teams/{id}/edit", s.requireAdmin(s.handleAdminTeamForm))
	mux.HandleFunc("POST /admin/teams/save", s.requireAdmin(s.handleAdminTeamSave))
	mux.HandleFunc("POST /admin/teams/{id}/delete", s.requireAdmin(s.handleAdminTeamDelete))

	mux.HandleFunc("GET /admin/matches", s.requireAdmin(s.handleAdminMatches))
	mux.HandleFunc("GET /admin/matches/{id}/edit", s.requireAdmin(s.handleAdminMatchForm))
	mux.HandleFunc("POST /admin/matches/{id}/save", s.requireAdmin(s.handleAdminMatchSave))

	mux.HandleFunc("GET /admin/news", s.requireAdmin(s.handleAdminNews))
	mux.HandleFunc("GET /admin/news/new", s.requireAdmin(s.handleAdminNewsForm))
	mux.HandleFunc("GET /admin/news/{id}/edit", s.requireAdmin(s.handleAdminNewsForm))
	mux.HandleFunc("POST /admin/news/save", s.requireAdmin(s.handleAdminNewsSave))
	mux.HandleFunc("POST /admin/news/{id}/delete", s.requireAdmin(s.handleAdminNewsDelete))

	mux.HandleFunc("GET /admin/orders", s.requireAdmin(s.handleAdminOrders))

	return s.withUser(mux)
}

// ---------- Сессии и middleware ----------

type sessionStore struct {
	mu   sync.RWMutex
	data map[string]int // токен -> userID
}

func newSessionStore() *sessionStore { return &sessionStore{data: map[string]int{}} }

func (ss *sessionStore) create(userID int) string {
	b := make([]byte, 24)
	rand.Read(b)
	token := hex.EncodeToString(b)
	ss.mu.Lock()
	ss.data[token] = userID
	ss.mu.Unlock()
	return token
}

func (ss *sessionStore) get(token string) (int, bool) {
	ss.mu.RLock()
	defer ss.mu.RUnlock()
	id, ok := ss.data[token]
	return id, ok
}

func (ss *sessionStore) delete(token string) {
	ss.mu.Lock()
	delete(ss.data, token)
	ss.mu.Unlock()
}

const cookieName = "qpl_session"
const langCookie = "qpl_lang"

// currentLang возвращает выбранный язык интерфейса из cookie (по умолчанию ru).
func currentLang(r *http.Request) string {
	if c, err := r.Cookie(langCookie); err == nil && validLang(c.Value) {
		return c.Value
	}
	return "ru"
}

// handleSetLang сохраняет выбранный язык в cookie и возвращает на прежнюю страницу.
func (s *Server) handleSetLang(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if validLang(code) {
		http.SetCookie(w, &http.Cookie{
			Name: langCookie, Value: code, Path: "/", MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode,
		})
	}
	ref := r.Header.Get("Referer")
	if ref == "" {
		ref = "/"
	}
	http.Redirect(w, r, ref, http.StatusSeeOther)
}

func (s *Server) setSession(w http.ResponseWriter, userID int) {
	token := s.sessions.create(userID)
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(7 * 24 * time.Hour),
	})
}

func (s *Server) clearSession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.sessions.delete(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1})
}

// withUser подгружает текущего пользователя в контекст.
func (s *Server) withUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err == nil {
			if uid, ok := s.sessions.get(c.Value); ok {
				if u, err := s.st.UserByID(uid); err == nil {
					r = r.WithContext(context.WithValue(r.Context(), userKey, u))
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func currentUser(r *http.Request) *store.User {
	if u, ok := r.Context().Value(userKey).(*store.User); ok {
		return u
	}
	return nil
}

func (s *Server) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r) == nil {
			http.Redirect(w, r, "/login?next="+r.URL.Path, http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil {
			http.Redirect(w, r, "/login?next="+r.URL.Path, http.StatusSeeOther)
			return
		}
		if !u.IsAdmin() {
			http.Error(w, "403 — доступ только для администратора", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}
