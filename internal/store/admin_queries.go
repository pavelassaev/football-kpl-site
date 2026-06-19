package store

import (
	"database/sql"
	"fmt"
	"time"
)

// ---------- Команды (CRUD) ----------

func (s *Store) CreateTeam(t *Team) error {
	if t.Slug == "" {
		t.Slug = slugify(t.Name)
	}
	res, err := s.DB.Exec(`INSERT INTO teams(name,short,city,stadium,capacity,founded,color,slug,coach)
		VALUES(?,?,?,?,?,?,?,?,?)`, t.Name, t.Short, t.City, t.Stadium, t.Capacity, t.Founded, t.Color, t.Slug, t.Coach)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	t.ID = int(id)
	return nil
}

func (s *Store) UpdateTeam(t *Team) error {
	_, err := s.DB.Exec(`UPDATE teams SET name=?,short=?,city=?,stadium=?,capacity=?,founded=?,color=?,coach=? WHERE id=?`,
		t.Name, t.Short, t.City, t.Stadium, t.Capacity, t.Founded, t.Color, t.Coach, t.ID)
	return err
}

func (s *Store) DeleteTeam(id int) error {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM matches WHERE home_id=? OR away_id=?`, id, id).Scan(&n)
	if n > 0 {
		return fmt.Errorf("нельзя удалить команду: за ней закреплены матчи")
	}
	if _, err := s.DB.Exec(`DELETE FROM players WHERE team_id=?`, id); err != nil {
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM teams WHERE id=?`, id)
	return err
}

// ---------- Матчи (CRUD) ----------

func (s *Store) CreateMatch(m *Match) error {
	res, err := s.DB.Exec(`INSERT INTO matches(round,home_id,away_id,home_score,away_score,date,status,stadium)
		VALUES(?,?,?,?,?,?,?,?)`, m.Round, m.HomeID, m.AwayID, m.HomeScore, m.AwayScore, m.Date, m.Status, m.Stadium)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	m.ID = int(id)
	return nil
}

// UpdateMatchResult обновляет счёт и статус матча.
func (s *Store) UpdateMatchResult(id int, home, away sql.NullInt64, status string) error {
	_, err := s.DB.Exec(`UPDATE matches SET home_score=?, away_score=?, status=? WHERE id=?`, home, away, status, id)
	return err
}

func (s *Store) UpdateMatch(m *Match) error {
	_, err := s.DB.Exec(`UPDATE matches SET round=?,home_id=?,away_id=?,home_score=?,away_score=?,date=?,status=?,stadium=? WHERE id=?`,
		m.Round, m.HomeID, m.AwayID, m.HomeScore, m.AwayScore, m.Date, m.Status, m.Stadium, m.ID)
	return err
}

func (s *Store) DeleteMatch(id int) error {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM orders WHERE match_id=?`, id).Scan(&n)
	if n > 0 {
		return fmt.Errorf("нельзя удалить матч: на него проданы билеты")
	}
	if _, err := s.DB.Exec(`DELETE FROM ticket_types WHERE match_id=?`, id); err != nil {
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM matches WHERE id=?`, id)
	return err
}

// ---------- Новости (CRUD) ----------

func (s *Store) CreateNews(n *NewsItem) error {
	if n.Slug == "" {
		n.Slug = fmt.Sprintf("%s-%d", slugify(n.Title), time.Now().Unix()%100000)
	}
	if n.PublishedAt.IsZero() {
		n.PublishedAt = time.Now().UTC()
	}
	res, err := s.DB.Exec(`INSERT INTO news(title,slug,category,excerpt,body,author,image,published_at)
		VALUES(?,?,?,?,?,?,?,?)`, n.Title, n.Slug, n.Category, n.Excerpt, n.Body, n.Author, n.Image, n.PublishedAt)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	n.ID = int(id)
	return nil
}

func (s *Store) UpdateNews(n *NewsItem) error {
	_, err := s.DB.Exec(`UPDATE news SET title=?,category=?,excerpt=?,body=?,author=?,image=? WHERE id=?`,
		n.Title, n.Category, n.Excerpt, n.Body, n.Author, n.Image, n.ID)
	return err
}

func (s *Store) DeleteNews(id int) error {
	_, err := s.DB.Exec(`DELETE FROM news WHERE id=?`, id)
	return err
}
