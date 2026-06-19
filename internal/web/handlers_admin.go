package web

import (
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"qpl/internal/store"
)

func (s *Server) handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	counts := s.st.Counts()
	orders, _ := s.st.AllOrders()
	if len(orders) > 8 {
		orders = orders[:8]
	}
	s.renderAdmin(w, r, "admin_dashboard", "dashboard", "Панель управления", map[string]any{
		"Counts": counts,
		"Orders": orders,
	})
}

// ---------- Команды ----------

func (s *Server) handleAdminTeams(w http.ResponseWriter, r *http.Request) {
	teams, _ := s.st.AllTeams()
	s.renderAdmin(w, r, "admin_teams", "teams", "Команды", map[string]any{"Teams": teams})
}

func (s *Server) handleAdminTeamForm(w http.ResponseWriter, r *http.Request) {
	var team *store.Team
	if idStr := r.PathValue("id"); idStr != "" {
		id, _ := strconv.Atoi(idStr)
		t, err := s.st.TeamByID(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		team = t
	}
	s.renderAdmin(w, r, "admin_team_form", "teams", "Команда", map[string]any{"Team": team})
}

func (s *Server) handleAdminTeamSave(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	id, _ := strconv.Atoi(r.FormValue("id"))
	t := &store.Team{
		ID:       id,
		Name:     strings.TrimSpace(r.FormValue("name")),
		Short:    strings.ToUpper(strings.TrimSpace(r.FormValue("short"))),
		City:     strings.TrimSpace(r.FormValue("city")),
		Stadium:  strings.TrimSpace(r.FormValue("stadium")),
		Coach:    strings.TrimSpace(r.FormValue("coach")),
		Color:    r.FormValue("color"),
		Capacity: atoi(r.FormValue("capacity")),
		Founded:  atoi(r.FormValue("founded")),
	}
	if id == 0 {
		s.st.CreateTeam(t)
	} else {
		s.st.UpdateTeam(t)
	}
	http.Redirect(w, r, "/admin/teams", http.StatusSeeOther)
}

func (s *Server) handleAdminTeamDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	s.st.DeleteTeam(id)
	http.Redirect(w, r, "/admin/teams", http.StatusSeeOther)
}

// ---------- Матчи ----------

func (s *Server) handleAdminMatches(w http.ResponseWriter, r *http.Request) {
	matches, _ := s.st.AllMatches()
	s.renderAdmin(w, r, "admin_matches", "matches", "Матчи", map[string]any{"Matches": matches})
}

func (s *Server) handleAdminMatchForm(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	m, err := s.st.MatchByID(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.renderAdmin(w, r, "admin_match_form", "matches", "Результат матча", map[string]any{"Match": m})
}

func (s *Server) handleAdminMatchSave(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	id, _ := strconv.Atoi(r.PathValue("id"))
	status := r.FormValue("status")
	var home, away sql.NullInt64
	if status == "finished" {
		hs := r.FormValue("home_score")
		as := r.FormValue("away_score")
		if hs != "" && as != "" {
			home = sql.NullInt64{Int64: int64(atoi(hs)), Valid: true}
			away = sql.NullInt64{Int64: int64(atoi(as)), Valid: true}
		}
	}
	s.st.UpdateMatchResult(id, home, away, status)
	http.Redirect(w, r, "/admin/matches", http.StatusSeeOther)
}

// ---------- Новости ----------

func (s *Server) handleAdminNews(w http.ResponseWriter, r *http.Request) {
	news, _ := s.st.LatestNews(100)
	s.renderAdmin(w, r, "admin_news", "news", "Новости", map[string]any{"News": news})
}

func (s *Server) handleAdminNewsForm(w http.ResponseWriter, r *http.Request) {
	var item *store.NewsItem
	if idStr := r.PathValue("id"); idStr != "" {
		id, _ := strconv.Atoi(idStr)
		n, err := s.st.NewsByID(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		item = n
	}
	s.renderAdmin(w, r, "admin_news_form", "news", "Новость", map[string]any{"Item": item})
}

func (s *Server) handleAdminNewsSave(w http.ResponseWriter, r *http.Request) {
	// форма с файлом — multipart, лимит 10 МБ
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		r.ParseForm()
	}
	id, _ := strconv.Atoi(r.FormValue("id"))
	n := &store.NewsItem{
		ID:       id,
		Title:    strings.TrimSpace(r.FormValue("title")),
		Category: strings.TrimSpace(r.FormValue("category")),
		Excerpt:  strings.TrimSpace(r.FormValue("excerpt")),
		Body:     strings.TrimSpace(r.FormValue("body")),
		Author:   strings.TrimSpace(r.FormValue("author")),
	}
	if n.Author == "" {
		n.Author = "Редакция"
	}

	// текущее фото (при редактировании) сохраняем, если не загружено новое
	if id != 0 {
		if old, err := s.st.NewsByID(id); err == nil {
			n.Image = old.Image
		}
	}
	if r.FormValue("remove_image") == "1" {
		n.Image = ""
	}
	if path, err := s.saveUpload(r, "image"); err == nil && path != "" {
		n.Image = path
	}

	if id == 0 {
		s.st.CreateNews(n)
	} else {
		s.st.UpdateNews(n)
	}
	http.Redirect(w, r, "/admin/news", http.StatusSeeOther)
}

// saveUpload сохраняет загруженное изображение в uploads/news/
// и возвращает публичный путь вида /uploads/news/169...jpg.
func (s *Server) saveUpload(r *http.Request, field string) (string, error) {
	file, hdr, err := r.FormFile(field)
	if err != nil {
		return "", nil // файл не выбран — не ошибка
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(hdr.Filename))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
	default:
		return "", fmt.Errorf("неподдерживаемый формат: %s", ext)
	}

	if err := os.MkdirAll(filepath.Join(s.uploadsDir, "news"), 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%d%s", time.Now().UnixNano(), ext)
	dst, err := os.Create(filepath.Join(s.uploadsDir, "news", name))
	if err != nil {
		return "", err
	}
	defer dst.Close()
	if _, err := io.Copy(dst, file); err != nil {
		return "", err
	}
	return "/uploads/news/" + name, nil
}

func (s *Server) handleAdminNewsDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	s.st.DeleteNews(id)
	http.Redirect(w, r, "/admin/news", http.StatusSeeOther)
}

// ---------- Заказы ----------

func (s *Server) handleAdminOrders(w http.ResponseWriter, r *http.Request) {
	orders, _ := s.st.AllOrders()
	s.renderAdmin(w, r, "admin_orders", "orders", "Заказы", map[string]any{"Orders": orders})
}

// ---------- вспомогательные ----------

func (s *Server) renderAdmin(w http.ResponseWriter, r *http.Request, page, active, title string, data map[string]any) {
	data["Active"] = active
	s.render(w, r, page, &PageData{
		Title: title,
		Data:  data,
	})
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}
