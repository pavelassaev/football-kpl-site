package store

import (
	"database/sql"
	"sort"
	"time"
)

// ---------- Команды ----------

func scanTeam(rs interface{ Scan(...any) error }) (*Team, error) {
	t := &Team{}
	err := rs.Scan(&t.ID, &t.Name, &t.Short, &t.City, &t.Stadium, &t.Capacity, &t.Founded, &t.Color, &t.Slug, &t.Coach)
	return t, err
}

const teamCols = `id,name,short,city,stadium,capacity,founded,color,slug,coach`

func (s *Store) AllTeams() ([]*Team, error) {
	rows, err := s.DB.Query(`SELECT ` + teamCols + ` FROM teams ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Team
	for rows.Next() {
		t, err := scanTeam(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) teamMap() (map[int]*Team, error) {
	teams, err := s.AllTeams()
	if err != nil {
		return nil, err
	}
	m := make(map[int]*Team, len(teams))
	for _, t := range teams {
		m[t.ID] = t
	}
	return m, nil
}

func (s *Store) TeamBySlug(slug string) (*Team, error) {
	return scanTeam(s.DB.QueryRow(`SELECT `+teamCols+` FROM teams WHERE slug=?`, slug))
}

func (s *Store) TeamByID(id int) (*Team, error) {
	return scanTeam(s.DB.QueryRow(`SELECT `+teamCols+` FROM teams WHERE id=?`, id))
}

// ---------- Игроки ----------

func (s *Store) PlayersByTeam(teamID int) ([]*Player, error) {
	rows, err := s.DB.Query(`SELECT id,team_id,name,position,number,nationality,age,goals,assists,apps
		FROM players WHERE team_id=? ORDER BY number`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Player
	for rows.Next() {
		p := &Player{}
		if err := rows.Scan(&p.ID, &p.TeamID, &p.Name, &p.Position, &p.Number, &p.Nationality, &p.Age, &p.Goals, &p.Assists, &p.Apps); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AllPlayersJoined — все игроки лиги с данными клуба (нужно помощнику для
// распознавания имён и сравнения игроков).
func (s *Store) AllPlayersJoined() ([]*Player, error) {
	rows, err := s.DB.Query(`SELECT p.id,p.team_id,p.name,p.position,p.number,p.nationality,p.age,p.goals,p.assists,p.apps,
		t.name,t.short,t.color,t.slug
		FROM players p JOIN teams t ON t.id=p.team_id
		ORDER BY p.goals DESC, p.assists DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Player
	for rows.Next() {
		p := &Player{}
		if err := rows.Scan(&p.ID, &p.TeamID, &p.Name, &p.Position, &p.Number, &p.Nationality, &p.Age,
			&p.Goals, &p.Assists, &p.Apps, &p.TeamName, &p.TeamShort, &p.TeamColor, &p.TeamSlug); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) TopScorers(limit int) ([]*Player, error) {
	rows, err := s.DB.Query(`SELECT p.id,p.team_id,p.name,p.position,p.number,p.nationality,p.age,p.goals,p.assists,p.apps,
		t.name,t.short,t.color,t.slug
		FROM players p JOIN teams t ON t.id=p.team_id
		WHERE p.goals > 0
		ORDER BY p.goals DESC, p.assists DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Player
	for rows.Next() {
		p := &Player{}
		if err := rows.Scan(&p.ID, &p.TeamID, &p.Name, &p.Position, &p.Number, &p.Nationality, &p.Age,
			&p.Goals, &p.Assists, &p.Apps, &p.TeamName, &p.TeamShort, &p.TeamColor, &p.TeamSlug); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ---------- Матчи ----------

func (s *Store) scanMatches(query string, args ...any) ([]*Match, error) {
	teams, err := s.teamMap()
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Match
	for rows.Next() {
		m := &Match{}
		if err := rows.Scan(&m.ID, &m.Round, &m.HomeID, &m.AwayID, &m.HomeScore, &m.AwayScore, &m.Date, &m.Status, &m.Stadium); err != nil {
			return nil, err
		}
		m.Home = teams[m.HomeID]
		m.Away = teams[m.AwayID]
		out = append(out, m)
	}
	return out, rows.Err()
}

const matchCols = `id,round,home_id,away_id,home_score,away_score,date,status,stadium`

func (s *Store) RecentMatches(limit int) ([]*Match, error) {
	return s.scanMatches(`SELECT `+matchCols+` FROM matches WHERE status='finished' ORDER BY date DESC, id DESC LIMIT ?`, limit)
}

func (s *Store) UpcomingMatches(limit int) ([]*Match, error) {
	return s.scanMatches(`SELECT `+matchCols+` FROM matches WHERE status='scheduled' ORDER BY date ASC, id ASC LIMIT ?`, limit)
}

func (s *Store) AllMatches() ([]*Match, error) {
	return s.scanMatches(`SELECT ` + matchCols + ` FROM matches ORDER BY round, date, id`)
}

func (s *Store) MatchesByTeam(teamID int) ([]*Match, error) {
	return s.scanMatches(`SELECT `+matchCols+` FROM matches WHERE home_id=? OR away_id=? ORDER BY round`, teamID, teamID)
}

func (s *Store) MatchByID(id int) (*Match, error) {
	teams, err := s.teamMap()
	if err != nil {
		return nil, err
	}
	m := &Match{}
	err = s.DB.QueryRow(`SELECT `+matchCols+` FROM matches WHERE id=?`, id).
		Scan(&m.ID, &m.Round, &m.HomeID, &m.AwayID, &m.HomeScore, &m.AwayScore, &m.Date, &m.Status, &m.Stadium)
	if err != nil {
		return nil, err
	}
	m.Home = teams[m.HomeID]
	m.Away = teams[m.AwayID]
	return m, nil
}

// Rounds возвращает список существующих туров и текущий (первый незавершённый).
func (s *Store) Rounds() (all []int, current int) {
	rows, _ := s.DB.Query(`SELECT DISTINCT round FROM matches ORDER BY round`)
	defer rows.Close()
	for rows.Next() {
		var r int
		rows.Scan(&r)
		all = append(all, r)
	}
	s.DB.QueryRow(`SELECT COALESCE(MIN(round),1) FROM matches WHERE status='scheduled'`).Scan(&current)
	if current == 0 && len(all) > 0 {
		current = all[len(all)-1]
	}
	return
}

func (s *Store) MatchesInRound(round int) ([]*Match, error) {
	return s.scanMatches(`SELECT `+matchCols+` FROM matches WHERE round=? ORDER BY date, id`, round)
}

// ---------- Турнирная таблица ----------

func (s *Store) Standings() ([]StandingRow, error) {
	teams, err := s.AllTeams()
	if err != nil {
		return nil, err
	}
	rowByID := map[int]*StandingRow{}
	var rows []*StandingRow
	for _, t := range teams {
		r := &StandingRow{Team: t}
		rowByID[t.ID] = r
		rows = append(rows, r)
	}

	matches, err := s.scanMatches(`SELECT ` + matchCols + ` FROM matches WHERE status='finished' ORDER BY date, id`)
	if err != nil {
		return nil, err
	}
	for _, m := range matches {
		if !m.HomeScore.Valid || !m.AwayScore.Valid {
			continue
		}
		hs, as := int(m.HomeScore.Int64), int(m.AwayScore.Int64)
		h, a := rowByID[m.HomeID], rowByID[m.AwayID]
		if h == nil || a == nil {
			continue
		}
		h.Played++
		a.Played++
		h.GF += hs
		h.GA += as
		a.GF += as
		a.GA += hs
		switch {
		case hs > as:
			h.Won++
			a.Lost++
			h.Points += 3
			h.Form = append(h.Form, "W")
			a.Form = append(a.Form, "L")
		case hs < as:
			a.Won++
			h.Lost++
			a.Points += 3
			h.Form = append(h.Form, "L")
			a.Form = append(a.Form, "W")
		default:
			h.Drawn++
			a.Drawn++
			h.Points++
			a.Points++
			h.Form = append(h.Form, "D")
			a.Form = append(a.Form, "D")
		}
	}

	out := make([]StandingRow, 0, len(rows))
	for _, r := range rows {
		r.GD = r.GF - r.GA
		if len(r.Form) > 5 {
			r.Form = r.Form[len(r.Form)-5:]
		}
		out = append(out, *r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Points != out[j].Points {
			return out[i].Points > out[j].Points
		}
		if out[i].GD != out[j].GD {
			return out[i].GD > out[j].GD
		}
		if out[i].GF != out[j].GF {
			return out[i].GF > out[j].GF
		}
		return out[i].Team.Name < out[j].Team.Name
	})
	for i := range out {
		out[i].Pos = i + 1
	}
	return out, nil
}

// ---------- Новости ----------

func scanNews(rs interface{ Scan(...any) error }) (*NewsItem, error) {
	n := &NewsItem{}
	err := rs.Scan(&n.ID, &n.Title, &n.Slug, &n.Category, &n.Excerpt, &n.Body, &n.Author, &n.Image, &n.PublishedAt)
	return n, err
}

const newsCols = `id,title,slug,category,excerpt,body,author,image,published_at`

func (s *Store) LatestNews(limit int) ([]*NewsItem, error) {
	rows, err := s.DB.Query(`SELECT `+newsCols+` FROM news ORDER BY published_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*NewsItem
	for rows.Next() {
		n, err := scanNews(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) NewsBySlug(slug string) (*NewsItem, error) {
	return scanNews(s.DB.QueryRow(`SELECT `+newsCols+` FROM news WHERE slug=?`, slug))
}

func (s *Store) NewsByID(id int) (*NewsItem, error) {
	return scanNews(s.DB.QueryRow(`SELECT `+newsCols+` FROM news WHERE id=?`, id))
}

// ---------- Билеты ----------

func (s *Store) TicketTypesByMatch(matchID int) ([]*TicketType, error) {
	rows, err := s.DB.Query(`SELECT id,match_id,name,sector,price,capacity,sold,color
		FROM ticket_types WHERE match_id=? ORDER BY price`, matchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*TicketType
	for rows.Next() {
		t := &TicketType{}
		if err := rows.Scan(&t.ID, &t.MatchID, &t.Name, &t.Sector, &t.Price, &t.Capacity, &t.Sold, &t.Color); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) TicketTypeByID(id int) (*TicketType, error) {
	t := &TicketType{}
	err := s.DB.QueryRow(`SELECT id,match_id,name,sector,price,capacity,sold,color FROM ticket_types WHERE id=?`, id).
		Scan(&t.ID, &t.MatchID, &t.Name, &t.Sector, &t.Price, &t.Capacity, &t.Sold, &t.Color)
	return t, err
}

// MatchesWithTickets — предстоящие матчи, на которые есть билеты.
func (s *Store) MatchesWithTickets(limit int) ([]*Match, error) {
	return s.scanMatches(`SELECT `+matchCols+` FROM matches
		WHERE status='scheduled' AND id IN (SELECT DISTINCT match_id FROM ticket_types)
		ORDER BY date ASC LIMIT ?`, limit)
}

// ---------- Заказы ----------

func (s *Store) CreateOrder(o *Order) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO orders(code,user_id,match_id,ticket_type_id,qty,total,status,buyer_name,created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, o.Code, o.UserID, o.MatchID, o.TicketTypeID, o.Qty, o.Total, o.Status, o.BuyerName, time.Now().UTC())
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	o.ID = int(id)
	if _, err := tx.Exec(`UPDATE ticket_types SET sold = sold + ? WHERE id=?`, o.Qty, o.TicketTypeID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) scanOrders(query string, args ...any) ([]*Order, error) {
	teams, err := s.teamMap()
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Order
	for rows.Next() {
		o := &Order{Match: &Match{}}
		var hs, as sql.NullInt64
		if err := rows.Scan(&o.ID, &o.Code, &o.UserID, &o.MatchID, &o.TicketTypeID, &o.Qty, &o.Total, &o.Status,
			&o.BuyerName, &o.CreatedAt, &o.TypeName, &o.Sector,
			&o.Match.ID, &o.Match.Round, &o.Match.HomeID, &o.Match.AwayID, &hs, &as, &o.Match.Date, &o.Match.Status,
			&o.UserName, &o.UserMail); err != nil {
			return nil, err
		}
		o.Match.HomeScore, o.Match.AwayScore = hs, as
		o.Match.Home = teams[o.Match.HomeID]
		o.Match.Away = teams[o.Match.AwayID]
		out = append(out, o)
	}
	return out, rows.Err()
}

const orderJoin = `SELECT o.id,o.code,o.user_id,o.match_id,o.ticket_type_id,o.qty,o.total,o.status,o.buyer_name,o.created_at,
	tt.name,tt.sector,
	m.id,m.round,m.home_id,m.away_id,m.home_score,m.away_score,m.date,m.status,
	u.name,u.email
	FROM orders o
	JOIN ticket_types tt ON tt.id=o.ticket_type_id
	JOIN matches m ON m.id=o.match_id
	JOIN users u ON u.id=o.user_id`

func (s *Store) OrdersByUser(userID int) ([]*Order, error) {
	return s.scanOrders(orderJoin+` WHERE o.user_id=? ORDER BY o.created_at DESC`, userID)
}

func (s *Store) AllOrders() ([]*Order, error) {
	return s.scanOrders(orderJoin + ` ORDER BY o.created_at DESC`)
}

func (s *Store) OrderByCode(code string) (*Order, error) {
	list, err := s.scanOrders(orderJoin+` WHERE o.code=?`, code)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, sql.ErrNoRows
	}
	return list[0], nil
}

// ---------- Пользователи ----------

func scanUser(rs interface{ Scan(...any) error }) (*User, error) {
	u := &User{}
	err := rs.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &u.CreatedAt)
	return u, err
}

func (s *Store) UserByEmail(email string) (*User, error) {
	return scanUser(s.DB.QueryRow(`SELECT id,email,name,password_hash,role,created_at FROM users WHERE email=?`, email))
}

func (s *Store) UserByID(id int) (*User, error) {
	return scanUser(s.DB.QueryRow(`SELECT id,email,name,password_hash,role,created_at FROM users WHERE id=?`, id))
}

func (s *Store) CreateUser(email, name, hash string) (*User, error) {
	res, err := s.DB.Exec(`INSERT INTO users(email,name,password_hash,role,created_at) VALUES(?,?,?, 'user', ?)`,
		email, name, hash, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.UserByID(int(id))
}

// ---------- Статистика для админки ----------

type Counts struct {
	Teams, Players, Matches, Played, News, Users, Orders, Revenue int
}

func (s *Store) Counts() Counts {
	var c Counts
	s.DB.QueryRow(`SELECT COUNT(*) FROM teams`).Scan(&c.Teams)
	s.DB.QueryRow(`SELECT COUNT(*) FROM players`).Scan(&c.Players)
	s.DB.QueryRow(`SELECT COUNT(*) FROM matches`).Scan(&c.Matches)
	s.DB.QueryRow(`SELECT COUNT(*) FROM matches WHERE status='finished'`).Scan(&c.Played)
	s.DB.QueryRow(`SELECT COUNT(*) FROM news`).Scan(&c.News)
	s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&c.Users)
	s.DB.QueryRow(`SELECT COUNT(*) FROM orders`).Scan(&c.Orders)
	s.DB.QueryRow(`SELECT COALESCE(SUM(total),0) FROM orders WHERE status='paid'`).Scan(&c.Revenue)
	return c
}
