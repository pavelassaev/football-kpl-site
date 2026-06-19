package web

import (
	"crypto/rand"
	"net/http"
	"strconv"
	"strings"

	"qpl/internal/store"
)

func (s *Server) handleTickets(w http.ResponseWriter, r *http.Request) {
	matches, _ := s.st.MatchesWithTickets(30)
	type row struct {
		Match    *store.Match
		MinPrice int
		Left     int
	}
	var rows []row
	for _, m := range matches {
		tt, _ := s.st.TicketTypesByMatch(m.ID)
		left := 0
		for _, t := range tt {
			left += t.Available()
		}
		rows = append(rows, row{Match: m, MinPrice: minPrice(tt), Left: left})
	}
	s.render(w, r, "tickets", &PageData{
		Title:  "Билеты",
		Active: "tickets",
		Data:   map[string]any{"Rows": rows},
	})
}

func (s *Server) handleTicketMatch(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	m, err := s.st.MatchByID(id)
	if err != nil || m.Status != "scheduled" {
		http.NotFound(w, r)
		return
	}
	tt, _ := s.st.TicketTypesByMatch(id)
	s.render(w, r, "ticket_select", &PageData{
		Title:  "Билеты — " + m.Home.Name + " vs " + m.Away.Name,
		Active: "tickets",
		Data:   map[string]any{"Match": m, "Types": tt},
	})
}

// POST /checkout — страница оплаты со сводкой заказа.
func (s *Server) handleCheckoutForm(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	matchID, _ := strconv.Atoi(r.FormValue("match_id"))
	typeID, _ := strconv.Atoi(r.FormValue("ticket_type_id"))
	qty, _ := strconv.Atoi(r.FormValue("qty"))

	if currentUser(r) == nil {
		http.Redirect(w, r, "/login?next=/tickets/"+strconv.Itoa(matchID), http.StatusSeeOther)
		return
	}
	s.renderCheckout(w, r, matchID, typeID, qty, "")
}

func (s *Server) renderCheckout(w http.ResponseWriter, r *http.Request, matchID, typeID, qty int, errMsg string) {
	m, err := s.st.MatchByID(matchID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	tt, err := s.st.TicketTypeByID(typeID)
	if err != nil || tt.MatchID != matchID {
		http.Error(w, "категория билета не найдена", http.StatusBadRequest)
		return
	}
	if qty < 1 {
		qty = 1
	}
	if qty > 6 {
		qty = 6
	}
	s.render(w, r, "checkout", &PageData{
		Title:  "Оплата",
		Active: "tickets",
		Err:    errMsg,
		Data: map[string]any{
			"Match": m,
			"Type":  tt,
			"Qty":   qty,
			"Total": tt.Price * qty,
		},
	})
}

// POST /checkout/pay — обработка прототипа платежа и создание заказа.
func (s *Server) handlePay(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	u := currentUser(r)
	matchID, _ := strconv.Atoi(r.FormValue("match_id"))
	typeID, _ := strconv.Atoi(r.FormValue("ticket_type_id"))
	qty, _ := strconv.Atoi(r.FormValue("qty"))
	if qty < 1 {
		qty = 1
	}
	if qty > 6 {
		qty = 6
	}

	tt, err := s.st.TicketTypeByID(typeID)
	if err != nil || tt.MatchID != matchID {
		http.Error(w, "категория билета не найдена", http.StatusBadRequest)
		return
	}

	// валидация прототипа карты
	card := digitsOnly(r.FormValue("card_number"))
	holder := strings.TrimSpace(r.FormValue("card_holder"))
	exp := strings.TrimSpace(r.FormValue("card_exp"))
	cvc := digitsOnly(r.FormValue("card_cvc"))

	if msg := validateCard(card, holder, exp, cvc); msg != "" {
		s.renderCheckout(w, r, matchID, typeID, qty, msg)
		return
	}
	if qty > tt.Available() {
		s.renderCheckout(w, r, matchID, typeID, qty, "К сожалению, осталось меньше билетов, чем вы выбрали.")
		return
	}

	order := &store.Order{
		Code:         genCode(),
		UserID:       u.ID,
		MatchID:      matchID,
		TicketTypeID: typeID,
		Qty:          qty,
		Total:        tt.Price * qty,
		Status:       "paid",
		BuyerName:    holder,
	}
	if err := s.st.CreateOrder(order); err != nil {
		s.renderCheckout(w, r, matchID, typeID, qty, "Не удалось оформить заказ. Попробуйте ещё раз.")
		return
	}
	http.Redirect(w, r, "/account/orders/"+order.Code+"?new=1", http.StatusSeeOther)
}

func (s *Server) handleAccount(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	orders, _ := s.st.OrdersByUser(u.ID)
	s.render(w, r, "account", &PageData{
		Title: "Личный кабинет",
		Data:  map[string]any{"Orders": orders},
	})
}

func (s *Server) handleOrderTicket(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	o, err := s.st.OrderByCode(r.PathValue("code"))
	if err != nil || (o.UserID != u.ID && !u.IsAdmin()) {
		http.NotFound(w, r)
		return
	}
	s.render(w, r, "ticket", &PageData{
		Title: "Билет " + o.Code,
		Data:  map[string]any{"Order": o, "IsNew": r.URL.Query().Get("new") == "1"},
	})
}

// ---------- вспомогательные ----------

func digitsOnly(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c >= '0' && c <= '9' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

func validateCard(card, holder, exp, cvc string) string {
	if holder == "" {
		return "Укажите имя владельца карты."
	}
	if len(card) < 13 || len(card) > 19 {
		return "Номер карты должен содержать 13–19 цифр."
	}
	if !luhn(card) {
		return "Проверьте номер карты — он введён неверно."
	}
	if len(exp) != 5 || exp[2] != '/' {
		return "Срок действия укажите в формате ММ/ГГ."
	}
	mm, _ := strconv.Atoi(exp[:2])
	if mm < 1 || mm > 12 {
		return "Некорректный месяц в сроке действия карты."
	}
	if len(cvc) < 3 || len(cvc) > 4 {
		return "CVC должен содержать 3 цифры."
	}
	return ""
}

// luhn — проверка номера карты по алгоритму Луна.
func luhn(num string) bool {
	sum := 0
	alt := false
	for i := len(num) - 1; i >= 0; i-- {
		d := int(num[i] - '0')
		if alt {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
	}
	return sum%10 == 0
}

func genCode() string {
	const letters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 6)
	rand.Read(b)
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return "QPL-" + string(b)
}
