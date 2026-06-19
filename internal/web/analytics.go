package web

import (
	"math"

	"qpl/internal/store"
)

// ============================================================================
//  Аналитика помощника: рейтинги, прогноз матча (Пуассон), очные встречи.
// ============================================================================

// teamRating — обобщённая сила команды по текущей форме и статистике.
func teamRating(r *store.StandingRow) float64 {
	if r == nil || r.Played == 0 {
		return 1.2
	}
	ppg := float64(r.Points) / float64(r.Played)      // очки за игру
	gdpg := float64(r.GD) / float64(r.Played)         // разница мячей за игру
	form := formPerGame(r.Form)                        // форма (последние матчи)
	return ppg + 0.35*gdpg + 0.25*form
}

func formPerGame(form []string) float64 {
	if len(form) == 0 {
		return 1.2
	}
	sum := 0
	for _, f := range form {
		switch f {
		case "W":
			sum += 3
		case "D":
			sum++
		}
	}
	return float64(sum) / float64(len(form))
}

// matchPrediction — результат прогноза.
type matchPrediction struct {
	PHome, PDraw, PAway float64
	EgHome, EgAway      float64
	Neutral             bool
}

// predictMatch оценивает исход через ожидаемые голы и модель Пуассона.
func predictMatch(home, away *store.StandingRow, neutral bool) matchPrediction {
	adv := 0.30
	if neutral {
		adv = 0.0
	}
	d := (teamRating(home) + adv) - teamRating(away)
	lamH := clampF(1.35+0.45*d, 0.25, 4.2)
	lamA := clampF(1.15-0.45*d, 0.25, 4.2)

	var pH, pD, pA float64
	for h := 0; h <= 6; h++ {
		for a := 0; a <= 6; a++ {
			p := poissonPMF(lamH, h) * poissonPMF(lamA, a)
			switch {
			case h > a:
				pH += p
			case h == a:
				pD += p
			default:
				pA += p
			}
		}
	}
	total := pH + pD + pA
	if total > 0 {
		pH, pD, pA = pH/total, pD/total, pA/total
	}
	return matchPrediction{PHome: pH, PDraw: pD, PAway: pA, EgHome: lamH, EgAway: lamA, Neutral: neutral}
}

func poissonPMF(lambda float64, k int) float64 {
	return math.Exp(-lambda) * math.Pow(lambda, float64(k)) / factorial(k)
}

func factorial(k int) float64 {
	f := 1.0
	for i := 2; i <= k; i++ {
		f *= float64(i)
	}
	return f
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func pct(x float64) int { return int(math.Round(x * 100)) }

// standingOf возвращает строку таблицы для команды.
func standingOf(rows []store.StandingRow, teamID int) *store.StandingRow {
	for i := range rows {
		if rows[i].Team.ID == teamID {
			return &rows[i]
		}
	}
	return nil
}

// headToHead возвращает сыгранные очные матчи двух команд (новые первыми).
func (s *Server) headToHead(aID, bID int) []*store.Match {
	all, _ := s.st.AllMatches()
	var out []*store.Match
	for i := len(all) - 1; i >= 0; i-- {
		m := all[i]
		if m.Status != "finished" {
			continue
		}
		if (m.HomeID == aID && m.AwayID == bID) || (m.HomeID == bID && m.AwayID == aID) {
			out = append(out, m)
		}
	}
	return out
}

// fixtureBetween ищет запланированный матч между командами (для прогноза с учётом поля).
func (s *Server) fixtureBetween(aID, bID int) *store.Match {
	all, _ := s.st.AllMatches()
	for _, m := range all {
		if m.Status == "scheduled" &&
			((m.HomeID == aID && m.AwayID == bID) || (m.HomeID == bID && m.AwayID == aID)) {
			return m
		}
	}
	return nil
}
