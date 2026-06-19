package web

import (
	"net/http"
	"strconv"

	"qpl/internal/store"
)

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	standings, _ := s.st.Standings()
	top := standings
	if len(top) > 6 {
		top = top[:6]
	}
	upcoming, _ := s.st.MatchesWithTickets(1)
	var featured *store.Match
	if len(upcoming) > 0 {
		featured = upcoming[0]
	}
	var featuredTickets []*store.TicketType
	if featured != nil {
		featuredTickets, _ = s.st.TicketTypesByMatch(featured.ID)
	}
	recent, _ := s.st.RecentMatches(6)
	var recentRound int
	if len(recent) > 0 {
		recentRound = recent[0].Round
	}
	roundMatches, _ := s.st.MatchesInRound(recentRound)
	news, _ := s.st.LatestNews(3)
	scorers, _ := s.st.TopScorers(5)

	s.render(w, r, "home", &PageData{
		Title:  "Главная",
		Active: "home",
		Data: map[string]any{
			"Standings":       top,
			"Featured":        featured,
			"FeaturedTickets": minPrice(featuredTickets),
			"RecentRound":     recentRound,
			"RoundMatches":    roundMatches,
			"News":            news,
			"Scorers":         scorers,
		},
	})
}

func minPrice(types []*store.TicketType) int {
	min := 0
	for _, t := range types {
		if min == 0 || t.Price < min {
			min = t.Price
		}
	}
	return min
}

func (s *Server) handleStandings(w http.ResponseWriter, r *http.Request) {
	standings, _ := s.st.Standings()
	s.render(w, r, "standings", &PageData{
		Title:  "Турнирная таблица",
		Active: "standings",
		Data:   map[string]any{"Standings": standings},
	})
}

func (s *Server) handleMatches(w http.ResponseWriter, r *http.Request) {
	allRounds, current := s.st.Rounds()
	sel := current
	if q := r.URL.Query().Get("round"); q != "" {
		if n, err := strconv.Atoi(q); err == nil {
			sel = n
		}
	}
	matches, _ := s.st.MatchesInRound(sel)
	s.render(w, r, "matches", &PageData{
		Title:  "Матчи",
		Active: "matches",
		Data: map[string]any{
			"Rounds":   allRounds,
			"Selected": sel,
			"Current":  current,
			"Matches":  matches,
		},
	})
}

func (s *Server) handleMatch(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	m, err := s.st.MatchByID(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	tickets, _ := s.st.TicketTypesByMatch(id)
	s.render(w, r, "match", &PageData{
		Title:  m.Home.Name + " — " + m.Away.Name,
		Active: "matches",
		Data: map[string]any{
			"Match":   m,
			"Tickets": tickets,
		},
	})
}

func (s *Server) handleClubs(w http.ResponseWriter, r *http.Request) {
	teams, _ := s.st.AllTeams()
	s.render(w, r, "clubs", &PageData{
		Title:  "Клубы",
		Active: "clubs",
		Data:   map[string]any{"Teams": teams},
	})
}

func (s *Server) handleClub(w http.ResponseWriter, r *http.Request) {
	t, err := s.st.TeamBySlug(r.PathValue("slug"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	players, _ := s.st.PlayersByTeam(t.ID)
	matches, _ := s.st.MatchesByTeam(t.ID)
	standings, _ := s.st.Standings()
	var row *store.StandingRow
	for i := range standings {
		if standings[i].Team.ID == t.ID {
			row = &standings[i]
			break
		}
	}
	s.render(w, r, "club", &PageData{
		Title:  t.Name,
		Active: "clubs",
		Data: map[string]any{
			"Team":     t,
			"Players":  players,
			"Matches":  matches,
			"Standing": row,
		},
	})
}

func (s *Server) handleScorers(w http.ResponseWriter, r *http.Request) {
	scorers, _ := s.st.TopScorers(25)
	s.render(w, r, "scorers", &PageData{
		Title:  "Бомбардиры",
		Active: "scorers",
		Data:   map[string]any{"Scorers": scorers},
	})
}

func (s *Server) handleNews(w http.ResponseWriter, r *http.Request) {
	news, _ := s.st.LatestNews(20)
	s.render(w, r, "news", &PageData{
		Title:  "Новости",
		Active: "news",
		Data:   map[string]any{"News": news},
	})
}

func (s *Server) handleArticle(w http.ResponseWriter, r *http.Request) {
	n, err := s.st.NewsBySlug(r.PathValue("slug"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	more, _ := s.st.LatestNews(4)
	s.render(w, r, "article", &PageData{
		Title:  n.Title,
		Active: "news",
		Data:   map[string]any{"Article": n, "More": more},
	})
}
