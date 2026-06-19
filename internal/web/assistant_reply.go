package web

import (
	"fmt"
	"strings"
	"time"

	"qpl/internal/store"
)

// ============================================================================
//  Генерация ответов помощника «Дос» (официальный тон, на «вы», RU/KZ/EN).
// ============================================================================

func (s *Server) respond(p parsed, raw string, ctx *chatCtx) (string, []string) {
	lang := p.Lang
	switch p.Intent {
	case "greeting":
		return L(lang,
			"Здравствуйте! Я Дос — виртуальный помощник лиги QPL. Подскажу турнирную таблицу, расписание матчей, цены на билеты и бомбардиров, помогу сравнить команды и оценить шансы в предстоящем матче. Чем могу помочь?",
			"Сәлеметсіз бе! Мен Дос — QPL лигасының виртуалды көмекшісімін. Кесте, матч кестесі, билет бағасы мен голшылар туралы айтып беремін, командаларды салыстырып, матч мүмкіндіктерін бағалауға көмектесемін. Немен көмектесейін?",
			"Hello! I am Dos, the QPL league virtual assistant. I can help with the standings, fixtures, ticket prices and top scorers, compare teams and estimate match odds. How can I help you?"),
			defChips(lang)

	case "thanks":
		return L(lang, "Рад был помочь. Обращайтесь! ⚽",
			"Көмектескеніме қуаныштымын. Хабарласыңыз! ⚽",
			"Glad to help. Feel free to ask anytime! ⚽"), defChips(lang)

	case "smalltalk":
		return L(lang,
			"Всё отлично, спасибо! 😊 Готов помочь с лигой. Можете спросить, например: «кто лидер?», «когда ближайший матч?» или «сколько стоят билеты?»",
			"Бәрі тамаша, рақмет! 😊 Лига бойынша көмектесемін. Мысалы: «көшбасшы кім?», «жақын матч қашан?» немесе «билет қанша тұрады?»",
			"All good, thank you! 😊 I am here to help with the league. Try asking: “who is the leader?”, “when is the next match?” or “how much are tickets?”"),
			defChips(lang)

	case "standings":
		return s.replyStandings(lang, p, ctx)
	case "scorers":
		return s.replyScorers(lang)
	case "nextmatch":
		return s.replyNextMatch(lang, p, ctx)
	case "tickets":
		return s.replyTickets(lang, p, ctx)
	case "howbuy":
		return s.replyHowBuy(lang)
	case "account":
		return s.replyAccount(lang)
	case "club":
		return s.replyClub(lang, p, ctx)
	case "playerInfo":
		return s.replyPlayer(lang, p)
	case "news":
		return s.replyNews(lang)
	case "compareTeams":
		return s.replyCompareTeams(lang, p, ctx)
	case "comparePlayers":
		return s.replyComparePlayers(lang, p)
	case "predict":
		return s.replyPredict(lang, p, ctx)
	case "help":
		return s.replyHelp(lang)
	default:
		return s.replyFallback(lang)
	}
}

// ---------- Разрешение сущностей (с учётом памяти диалога) ----------

func (s *Server) resolveTeam(p parsed, ctx *chatCtx) *store.Team {
	if len(p.Ent.Teams) > 0 {
		return p.Ent.Teams[0]
	}
	for _, id := range ctx.Teams {
		if t, err := s.st.TeamByID(id); err == nil {
			return t
		}
	}
	return nil
}

func (s *Server) resolveTwoTeams(p parsed, ctx *chatCtx) (*store.Team, *store.Team) {
	ts := append([]*store.Team{}, p.Ent.Teams...)
	if len(ts) < 2 {
		for _, id := range ctx.Teams {
			dup := false
			for _, t := range ts {
				if t.ID == id {
					dup = true
				}
			}
			if !dup {
				if t, err := s.st.TeamByID(id); err == nil {
					ts = append(ts, t)
				}
			}
		}
	}
	if len(ts) >= 2 {
		return ts[0], ts[1]
	}
	if len(ts) == 1 {
		return ts[0], nil
	}
	return nil, nil
}

// ---------- Конкретные ответы ----------

func (s *Server) replyStandings(lang string, p parsed, ctx *chatCtx) (string, []string) {
	rows, _ := s.st.Standings()
	if team := s.resolveTeam(p, ctx); team != nil {
		if r := standingOf(rows, team.ID); r != nil {
			txt := L(lang,
				fmt.Sprintf("«%s» занимает <b>%d-е место</b>: %d очк. после %d матчей (В%d · Н%d · П%d), разница мячей %s.",
					team.Name, r.Pos, r.Points, r.Played, r.Won, r.Drawn, r.Lost, signedInt(r.GD)),
				fmt.Sprintf("«%s» — <b>%d-орында</b>: %d матчтан кейін %d ұпай (Ж%d · Т%d · Ж%d), доп айырмасы %s.",
					team.Name, r.Pos, r.Points, r.Played, r.Won, r.Drawn, r.Lost, signedInt(r.GD)),
				fmt.Sprintf("%s are <b>%d%s</b> with %d pts after %d games (W%d · D%d · L%d), goal difference %s.",
					team.Name, r.Pos, ord(r.Pos), r.Points, r.Played, r.Won, r.Drawn, r.Lost, signedInt(r.GD)))
			txt += " " + link(lang, "/standings", "полная таблица", "толық кесте", "full table") + "."
			return txt, []string{
				L(lang, "Ближайший матч "+team.Name, "Жақын матч "+team.Name, "Next match "+team.Name),
				L(lang, "Билеты", "Билеттер", "Tickets"),
				L(lang, "Сравнить команды", "Командаларды салыстыру", "Compare teams"),
			}
		}
	}
	if len(rows) >= 3 {
		txt := L(lang, "Текущие лидеры турнира:", "Турнир көшбасшылары:", "Current league leaders:") + "<br>"
		medals := []string{"🥇", "🥈", "🥉"}
		for i := 0; i < 3; i++ {
			txt += fmt.Sprintf("%s <b>%s</b> — %d<br>", medals[i], rows[i].Team.Name, rows[i].Points)
		}
		txt += link(lang, "/standings", "Полная турнирная таблица", "Толық турнирлік кесте", "Full standings") + "."
		return txt, []string{
			L(lang, "Место Кайрата", "Қайрат орны", "Kairat position"),
			L(lang, "Бомбардиры", "Голшылар", "Top scorers"),
			L(lang, "Прогноз на матч", "Матч болжамы", "Match prediction"),
		}
	}
	return link(lang, "/standings", "Турнирная таблица", "Турнирлік кесте", "Standings") + ".", defChips(lang)
}

func (s *Server) replyScorers(lang string) (string, []string) {
	sc, _ := s.st.TopScorers(5)
	if len(sc) == 0 {
		return link(lang, "/scorers", "Список бомбардиров", "Голшылар тізімі", "Top scorers"), defChips(lang)
	}
	head := L(lang, "⚽ Лучшие бомбардиры сезона:", "⚽ Маусымның үздік голшылары:", "⚽ Top scorers of the season:")
	var b strings.Builder
	b.WriteString(head + "<br>")
	for i, pl := range sc {
		b.WriteString(fmt.Sprintf("%d. %s (%s) — <b>%d</b><br>", i+1, pl.Name, pl.TeamName, pl.Goals))
	}
	b.WriteString(link(lang, "/scorers", "Полный список", "Толық тізім", "Full list") + ".")
	return b.String(), []string{
		L(lang, "Турнирная таблица", "Турнирлік кесте", "Standings"),
		L(lang, "Сравнить игроков", "Ойыншыларды салыстыру", "Compare players"),
		L(lang, "Билеты", "Билеттер", "Tickets"),
	}
}

func (s *Server) replyNextMatch(lang string, p parsed, ctx *chatCtx) (string, []string) {
	var m *store.Match
	team := s.resolveTeam(p, ctx)
	if team != nil {
		m = s.teamNextMatch(team.ID)
	}
	if m == nil {
		if up, _ := s.st.MatchesWithTickets(1); len(up) > 0 {
			m = up[0]
		} else if up, _ := s.st.UpcomingMatches(1); len(up) > 0 {
			m = up[0]
		}
	}
	if m == nil {
		return link(lang, "/matches", "Календарь матчей", "Матч кестесі", "Fixtures"), defChips(lang)
	}
	ctx.MatchID = m.ID
	head := L(lang, "📅 Ближайший матч", "📅 Жақын матч", "📅 Next match")
	if team != nil {
		head = L(lang, "📅 Ближайший матч "+team.Name, "📅 "+team.Name+" жақын матчы", "📅 "+team.Name+"'s next match")
	}
	txt := fmt.Sprintf("%s:<br><b>%s — %s</b><br>%s, %s<br>📍 «%s», %s<br>%s · %s",
		head, m.Home.Name, m.Away.Name, dateLoc(lang, m.Date), m.Date.Format("15:04"), m.Stadium, m.Home.City,
		link(lang, fmt.Sprintf("/tickets/%d", m.ID), "Купить билеты", "Билет сатып алу", "Buy tickets"),
		link(lang, "/matches", "весь календарь", "толық кесте", "all fixtures"))
	return txt, []string{
		L(lang, "Прогноз на этот матч", "Осы матч болжамы", "Predict this match"),
		L(lang, "Билеты на матч", "Матчқа билет", "Match tickets"),
		L(lang, "Турнирная таблица", "Турнирлік кесте", "Standings"),
	}
}

func (s *Server) replyTickets(lang string, p parsed, ctx *chatCtx) (string, []string) {
	m := s.ticketMatchFor(s.resolveTeam(p, ctx))
	if m == nil {
		return link(lang, "/tickets", "Все билеты", "Барлық билеттер", "All tickets"), defChips(lang)
	}
	ctx.MatchID = m.ID
	types, _ := s.st.TicketTypesByMatch(m.ID)
	head := L(lang,
		fmt.Sprintf("🎟️ Билеты на матч «%s — %s» (%s):", m.Home.Name, m.Away.Name, dateLoc(lang, m.Date)),
		fmt.Sprintf("🎟️ «%s — %s» матчына билеттер (%s):", m.Home.Name, m.Away.Name, dateLoc(lang, m.Date)),
		fmt.Sprintf("🎟️ Tickets for %s — %s (%s):", m.Home.Name, m.Away.Name, dateLoc(lang, m.Date)))
	var b strings.Builder
	b.WriteString(head + "<br>")
	for _, t := range types {
		freeLbl := L(lang, "свободно", "бос", "available")
		b.WriteString(fmt.Sprintf("• %s — <b>%s</b> (%s %s)<br>", t.Name, money(t.Price), freeLbl, num(t.Available())))
	}
	if p.Ent.Qty > 0 && len(types) > 0 {
		b.WriteString(L(lang,
			fmt.Sprintf("Для %d билетов выберите категорию на странице матча. ", p.Ent.Qty),
			fmt.Sprintf("%d билет үшін матч бетінен санатты таңдаңыз. ", p.Ent.Qty),
			fmt.Sprintf("For %d tickets, pick a category on the match page. ", p.Ent.Qty)))
	}
	b.WriteString(link(lang, fmt.Sprintf("/tickets/%d", m.ID), "Выбрать и купить →", "Таңдап, сатып алу →", "Select & buy →"))
	return b.String(), []string{
		L(lang, "Как купить билет", "Билетті қалай алу", "How to buy"),
		L(lang, "Ближайший матч", "Жақын матч", "Next match"),
		L(lang, "Все билеты", "Барлық билеттер", "All tickets"),
	}
}

func (s *Server) replyHowBuy(lang string) (string, []string) {
	return L(lang,
		"Купить билет просто:<br>1. Откройте раздел <a href=\"/tickets\">Билеты</a> и выберите матч.<br>2. Укажите категорию и количество (до 6).<br>3. Войдите или зарегистрируйтесь.<br>4. На странице оплаты введите данные карты — это <b>прототип</b> (тестовая карта <b>4242 4242 4242 4242</b>, любой срок и CVC).<br>Билет с QR-кодом появится в <a href=\"/account\">личном кабинете</a>.",
		"Билет алу оңай:<br>1. <a href=\"/tickets\">Билеттер</a> бөлімін ашып, матчты таңдаңыз.<br>2. Санат пен санды көрсетіңіз (6-ға дейін).<br>3. Кіріңіз немесе тіркеліңіз.<br>4. Төлем бетінде карта деректерін енгізіңіз — бұл <b>прототип</b> (тест картасы <b>4242 4242 4242 4242</b>).<br>QR-коды бар билет <a href=\"/account\">жеке кабинетте</a> пайда болады.",
		"Buying a ticket is easy:<br>1. Open <a href=\"/tickets\">Tickets</a> and choose a match.<br>2. Pick a category and quantity (up to 6).<br>3. Sign in or register.<br>4. On the payment page enter card details — it is a <b>prototype</b> (test card <b>4242 4242 4242 4242</b>).<br>Your QR ticket appears in your <a href=\"/account\">account</a>."),
		[]string{
			L(lang, "Билеты", "Билеттер", "Tickets"),
			L(lang, "Регистрация", "Тіркелу", "Register"),
		}
}

func (s *Server) replyAccount(lang string) (string, []string) {
	return L(lang,
		"Чтобы покупать билеты, нужен аккаунт. <a href=\"/register\">Зарегистрируйтесь</a> (имя, e-mail, пароль) или <a href=\"/login\">войдите</a>. Купленные билеты хранятся в <a href=\"/account\">личном кабинете</a>.<br>Демо-вход болельщика: <b>fan@qpl.kz / fan123</b>.",
		"Билет алу үшін аккаунт қажет. <a href=\"/register\">Тіркеліңіз</a> немесе <a href=\"/login\">кіріңіз</a>. Билеттер <a href=\"/account\">жеке кабинетте</a> сақталады.<br>Демо-кіру: <b>fan@qpl.kz / fan123</b>.",
		"You need an account to buy tickets. <a href=\"/register\">Register</a> or <a href=\"/login\">sign in</a>. Your tickets are stored in your <a href=\"/account\">account</a>.<br>Demo login: <b>fan@qpl.kz / fan123</b>."),
		[]string{
			L(lang, "Билеты", "Билеттер", "Tickets"),
			L(lang, "Как купить билет", "Қалай сатып алу", "How to buy"),
		}
}

func (s *Server) replyClub(lang string, p parsed, ctx *chatCtx) (string, []string) {
	team := s.resolveTeam(p, ctx)
	if team == nil {
		teams, _ := s.st.AllTeams()
		return L(lang,
			fmt.Sprintf("В лиге <b>%d клубов</b>: Кайрат, Астана, Тобол, Актобе, Ордабасы и другие. Все команды — на странице <a href=\"/clubs\">Клубы</a>.", len(teams)),
			fmt.Sprintf("Лигада <b>%d клуб</b> бар: Қайрат, Астана, Тобол және басқалары. Барлық командалар — <a href=\"/clubs\">Клубтар</a> бетінде.", len(teams)),
			fmt.Sprintf("There are <b>%d clubs</b> in the league: Kairat, Astana, Tobol and more. See all on the <a href=\"/clubs\">Clubs</a> page.", len(teams))),
			defChips(lang)
	}
	rows, _ := s.st.Standings()
	posLine := ""
	if r := standingOf(rows, team.ID); r != nil {
		posLine = L(lang,
			fmt.Sprintf("В таблице: %d-е место, %d очк.<br>", r.Pos, r.Points),
			fmt.Sprintf("Кестеде: %d-орын, %d ұпай.<br>", r.Pos, r.Points),
			fmt.Sprintf("Standings: %d%s, %d pts.<br>", r.Pos, ord(r.Pos), r.Points))
	}
	txt := fmt.Sprintf("<b>%s</b> 🛡️<br>%s %s<br>%s «%s» (%s)<br>%s %s · %s %d<br>%s%s",
		team.Name,
		L(lang, "Город:", "Қала:", "City:"), team.City,
		L(lang, "Стадион:", "Стадион:", "Stadium:"), team.Stadium, num(team.Capacity),
		L(lang, "Тренер:", "Бапкер:", "Coach:"), team.Coach,
		L(lang, "основан в", "құрылған", "founded"), team.Founded,
		posLine,
		link(lang, "/clubs/"+team.Slug, "Страница клуба →", "Клуб беті →", "Club page →"))
	return txt, []string{
		L(lang, "Ближайший матч "+team.Name, "Жақын матч "+team.Name, "Next match "+team.Name),
		L(lang, "Билеты", "Билеттер", "Tickets"),
		L(lang, "Сравнить команды", "Командаларды салыстыру", "Compare teams"),
	}
}

func (s *Server) replyPlayer(lang string, p parsed) (string, []string) {
	if len(p.Ent.Players) == 0 {
		return s.replyScorers(lang)
	}
	pl := p.Ent.Players[0]
	gpg := 0.0
	if pl.Apps > 0 {
		gpg = float64(pl.Goals) / float64(pl.Apps)
	}
	txt := fmt.Sprintf("<b>%s</b> (%s) — %s<br>%s %d · %s %d · %s %d<br>%s %.2f",
		pl.Name, pl.TeamName, posName(lang, pl.Position),
		L(lang, "Голы:", "Голдар:", "Goals:"), pl.Goals,
		L(lang, "Передачи:", "Пас:", "Assists:"), pl.Assists,
		L(lang, "Матчи:", "Матчтар:", "Apps:"), pl.Apps,
		L(lang, "Голов за матч:", "Матчына гол:", "Goals per game:"), gpg)
	return txt, []string{
		L(lang, "Бомбардиры", "Голшылар", "Top scorers"),
		L(lang, "Сравнить игроков", "Ойыншыларды салыстыру", "Compare players"),
		L(lang, "Клуб "+pl.TeamName, pl.TeamName+" клубы", pl.TeamName+" club"),
	}
}

func (s *Server) replyNews(lang string) (string, []string) {
	news, _ := s.st.LatestNews(3)
	if len(news) == 0 {
		return link(lang, "/news", "Новости", "Жаңалықтар", "News"), defChips(lang)
	}
	head := L(lang, "📰 Свежие новости лиги:", "📰 Лиганың соңғы жаңалықтары:", "📰 Latest league news:")
	var b strings.Builder
	b.WriteString(head + "<br>")
	for _, n := range news {
		b.WriteString(fmt.Sprintf("• <a href=\"/news/%s\">%s</a><br>", n.Slug, n.Title))
	}
	b.WriteString(link(lang, "/news", "Все материалы", "Барлық материалдар", "All articles") + ".")
	return b.String(), defChips(lang)
}

func (s *Server) replyCompareTeams(lang string, p parsed, ctx *chatCtx) (string, []string) {
	a, b := s.resolveTwoTeams(p, ctx)
	if a == nil || b == nil {
		return L(lang,
			"Назовите две команды для сравнения, например: «сравни Кайрат и Астану».",
			"Салыстыру үшін екі команданы атаңыз, мысалы: «Қайрат пен Астананы салыстыр».",
			"Name two teams to compare, e.g. “compare Kairat and Astana”."), defChips(lang)
	}
	rows, _ := s.st.Standings()
	ra, rb := standingOf(rows, a.ID), standingOf(rows, b.ID)
	if ra == nil || rb == nil {
		return L(lang, "Недостаточно данных для сравнения.", "Салыстыруға дерек жеткіліксіз.", "Not enough data to compare."), defChips(lang)
	}
	row := func(label string, x, y string) string {
		return fmt.Sprintf("%s: %s — <b>%s</b> · %s — <b>%s</b><br>", label, a.Short, x, b.Short, y)
	}
	var sb strings.Builder
	sb.WriteString(L(lang, "📊 Сравнение команд:", "📊 Командаларды салыстыру:", "📊 Team comparison:") + "<br>")
	sb.WriteString(fmt.Sprintf("<b>%s</b> vs <b>%s</b><br>", a.Name, b.Name))
	sb.WriteString(row(L(lang, "Место", "Орын", "Position"), fmt.Sprintf("%d", ra.Pos), fmt.Sprintf("%d", rb.Pos)))
	sb.WriteString(row(L(lang, "Очки", "Ұпай", "Points"), fmt.Sprintf("%d", ra.Points), fmt.Sprintf("%d", rb.Points)))
	sb.WriteString(row(L(lang, "В-Н-П", "Ж-Т-Ж", "W-D-L"),
		fmt.Sprintf("%d-%d-%d", ra.Won, ra.Drawn, ra.Lost), fmt.Sprintf("%d-%d-%d", rb.Won, rb.Drawn, rb.Lost)))
	sb.WriteString(row(L(lang, "Голы", "Голдар", "Goals"),
		fmt.Sprintf("%d:%d", ra.GF, ra.GA), fmt.Sprintf("%d:%d", rb.GF, rb.GA)))
	sb.WriteString(row(L(lang, "Форма", "Форма", "Form"), formStr(ra.Form), formStr(rb.Form)))

	// очные встречи
	h2h := s.headToHead(a.ID, b.ID)
	if len(h2h) > 0 {
		sb.WriteString(L(lang, "Очные встречи: ", "Өзара кездесулер: ", "Head-to-head: "))
		parts := []string{}
		for _, m := range h2h {
			parts = append(parts, fmt.Sprintf("%s %d:%d %s", m.Home.Short, m.HomeScore.Int64, m.AwayScore.Int64, m.Away.Short))
		}
		sb.WriteString(strings.Join(parts, ", ") + "<br>")
	}
	// вердикт
	better := a
	if rb.Pos < ra.Pos {
		better = b
	}
	sb.WriteString(L(lang,
		fmt.Sprintf("Сейчас выше в таблице — <b>%s</b>.", better.Name),
		fmt.Sprintf("Қазір кестеде жоғары — <b>%s</b>.", better.Name),
		fmt.Sprintf("Currently higher in the table — <b>%s</b>.", better.Name)))
	return sb.String(), []string{
		L(lang, "Прогноз на матч", "Матч болжамы", "Match prediction"),
		L(lang, "Билеты", "Билеттер", "Tickets"),
		L(lang, "Турнирная таблица", "Турнирлік кесте", "Standings"),
	}
}

func (s *Server) replyComparePlayers(lang string, p parsed) (string, []string) {
	if len(p.Ent.Players) < 2 {
		return L(lang,
			"Назовите двух игроков для сравнения по фамилии.",
			"Салыстыру үшін екі ойыншыны тегі бойынша атаңыз.",
			"Name two players (by surname) to compare."), defChips(lang)
	}
	a, b := p.Ent.Players[0], p.Ent.Players[1]
	line := func(pl *store.Player) string {
		return fmt.Sprintf("<b>%s</b> (%s): %s %d · %s %d · %s %d<br>",
			pl.Name, pl.TeamName,
			L(lang, "голы", "голдар", "goals"), pl.Goals,
			L(lang, "пас", "пас", "assists"), pl.Assists,
			L(lang, "матчи", "матчтар", "apps"), pl.Apps)
	}
	verdict := a
	if b.Goals+b.Assists > a.Goals+a.Assists {
		verdict = b
	}
	txt := L(lang, "⚽ Сравнение игроков:", "⚽ Ойыншыларды салыстыру:", "⚽ Player comparison:") + "<br>" +
		line(a) + line(b) +
		L(lang,
			fmt.Sprintf("По вкладу в голы (голы + пас) продуктивнее — <b>%s</b>.", verdict.Name),
			fmt.Sprintf("Гол + пас бойынша өнімдірек — <b>%s</b>.", verdict.Name),
			fmt.Sprintf("By goal involvements (goals + assists), more productive — <b>%s</b>.", verdict.Name))
	return txt, []string{
		L(lang, "Бомбардиры", "Голшылар", "Top scorers"),
		L(lang, "Сравнить команды", "Командаларды салыстыру", "Compare teams"),
	}
}

func (s *Server) replyPredict(lang string, p parsed, ctx *chatCtx) (string, []string) {
	a, b := s.resolveTwoTeams(p, ctx)
	if a == nil || b == nil {
		return L(lang,
			"Назовите две команды, и я оценю шансы. Например: «кто фаворит: Кайрат или Астана?»",
			"Екі команданы атаңыз, мен мүмкіндіктерін бағалаймын. Мысалы: «Қайрат па, Астана ма?»",
			"Name two teams and I will estimate the odds, e.g. “who is the favorite: Kairat or Astana?”"), defChips(lang)
	}
	rows, _ := s.st.Standings()
	ra, rb := standingOf(rows, a.ID), standingOf(rows, b.ID)

	// определяем дом/гости по реальному матчу, если он есть
	home, away := a, b
	rHome, rAway := ra, rb
	neutral := true
	if fx := s.fixtureBetween(a.ID, b.ID); fx != nil {
		neutral = false
		if fx.HomeID == b.ID {
			home, away = b, a
			rHome, rAway = rb, ra
		}
	}
	pr := predictMatch(rHome, rAway, neutral)

	favName := home.Name
	favP := pr.PHome
	if pr.PAway > pr.PHome {
		favName, favP = away.Name, pr.PAway
	}
	verdict := ""
	if absF(pr.PHome-pr.PAway) < 0.06 {
		verdict = L(lang, "силы примерно равны — ждём напряжённую игру.",
			"күштер шамалас — тартысты ойын күтілуде.",
			"the teams look evenly matched — expect a tight game.")
	} else {
		verdict = L(lang,
			fmt.Sprintf("небольшое преимущество у «%s» (~%d%%).", favName, pct(favP)),
			fmt.Sprintf("шамалы басымдық «%s» жағында (~%d%%).", favName, pct(favP)),
			fmt.Sprintf("a slight edge for %s (~%d%%).", favName, pct(favP)))
	}

	fieldNote := L(lang, " (с учётом домашнего поля «"+home.Name+"»)", " («"+home.Name+"» үй алаңын ескере отырып)", " (with "+home.Name+"’s home advantage)")
	if neutral {
		fieldNote = L(lang, " (нейтральное поле)", " (бейтарап алаң)", " (neutral venue)")
	}

	txt := fmt.Sprintf("📊 %s «%s» — «%s»%s:<br>", L(lang, "Прогноз на матч", "Матч болжамы", "Prediction for"), home.Name, away.Name, fieldNote)
	txt += fmt.Sprintf("• %s «%s» — <b>%d%%</b><br>", L(lang, "Победа", "Жеңіс", "Win"), home.Name, pct(pr.PHome))
	txt += fmt.Sprintf("• %s — <b>%d%%</b><br>", L(lang, "Ничья", "Тең", "Draw"), pct(pr.PDraw))
	txt += fmt.Sprintf("• %s «%s» — <b>%d%%</b><br>", L(lang, "Победа", "Жеңіс", "Win"), away.Name, pct(pr.PAway))
	txt += fmt.Sprintf("%s ~ %d:%d<br>", L(lang, "Ожидаемый счёт:", "Болжамды есеп:", "Expected score:"),
		int(pr.EgHome+0.5), int(pr.EgAway+0.5))
	txt += L(lang, "Вывод: ", "Қорытынды: ", "Verdict: ") + verdict + "<br>"
	txt += "<span style=\"opacity:.7;font-size:12px\">" + L(lang,
		"Это статистическая оценка по текущей форме, а не гарантия.",
		"Бұл ағымдағы форма бойынша статистикалық баға, кепілдік емес.",
		"This is a statistical estimate based on current form, not a guarantee.") + "</span>"

	chips := []string{
		L(lang, "Сравнить команды", "Командаларды салыстыру", "Compare teams"),
		L(lang, "Билеты", "Билеттер", "Tickets"),
		L(lang, "Турнирная таблица", "Турнирлік кесте", "Standings"),
	}
	if fx := s.fixtureBetween(a.ID, b.ID); fx != nil {
		ctx.MatchID = fx.ID
		chips[1] = L(lang, "Билеты на этот матч", "Осы матчқа билет", "Tickets for this match")
	}
	return txt, chips
}

func (s *Server) replyHelp(lang string) (string, []string) {
	return L(lang,
		"Я Дос — помощник сайта Премьер-лиги Казахстана. Вот что я умею:<br>• турнирная таблица и место любой команды;<br>• ближайший матч и расписание;<br>• цены на билеты и помощь с покупкой;<br>• бомбардиры и сравнение игроков;<br>• сравнение команд и <b>прогноз на матч</b>;<br>• новости лиги.<br>Спрашивайте на русском, казахском или английском — отвечу на языке вопроса.",
		"Мен Дос — Қазақстан Премьер-Лигасы сайтының көмекшісімін. Мен мынаны істей аламын:<br>• турнирлік кесте және команда орны;<br>• жақын матч пен кесте;<br>• билет бағасы және сатып алуға көмек;<br>• голшылар мен ойыншыларды салыстыру;<br>• командаларды салыстыру және <b>матч болжамы</b>;<br>• лига жаңалықтары.<br>Орысша, қазақша немесе ағылшынша сұраңыз.",
		"I am Dos, the assistant of the Kazakhstan Premier League site. I can help with:<br>• standings and any team’s position;<br>• next match and fixtures;<br>• ticket prices and buying help;<br>• top scorers and player comparison;<br>• team comparison and <b>match predictions</b>;<br>• league news.<br>Ask in Russian, Kazakh or English — I reply in your language."),
		defChips(lang)
}

func (s *Server) replyFallback(lang string) (string, []string) {
	return L(lang,
		"Пока я понимаю вопросы про лигу. Попробуйте, например:<br>• «какое место у Кайрата?»<br>• «когда ближайший матч?»<br>• «сколько стоят билеты?»<br>• «кто фаворит: Кайрат или Астана?»<br>Или выберите тему ниже.",
		"Әзірше мен лига туралы сұрақтарды түсінемін. Мысалы:<br>• «Қайрат нешінші орында?»<br>• «жақын матч қашан?»<br>• «билет қанша тұрады?»<br>• «кім фаворит: Қайрат па, Астана ма?»<br>Немесе төменнен таңдаңыз.",
		"For now I understand questions about the league. Try, for example:<br>• “where are Kairat in the table?”<br>• “when is the next match?”<br>• “how much are tickets?”<br>• “who is the favorite: Kairat or Astana?”<br>Or pick a topic below."),
		defChips(lang)
}

// ---------- Вспомогательные ----------

func (s *Server) teamNextMatch(teamID int) *store.Match {
	matches, _ := s.st.MatchesByTeam(teamID)
	for _, m := range matches {
		if m.Status == "scheduled" {
			return m
		}
	}
	return nil
}

func (s *Server) ticketMatchFor(team *store.Team) *store.Match {
	withTickets, _ := s.st.MatchesWithTickets(30)
	if team != nil {
		for _, m := range withTickets {
			if m.HomeID == team.ID || m.AwayID == team.ID {
				return m
			}
		}
	}
	if len(withTickets) > 0 {
		return withTickets[0]
	}
	return nil
}

func defChips(lang string) []string {
	return []string{
		L(lang, "Турнирная таблица", "Турнирлік кесте", "Standings"),
		L(lang, "Ближайший матч", "Жақын матч", "Next match"),
		L(lang, "Билеты", "Билеттер", "Tickets"),
		L(lang, "Бомбардиры", "Голшылар", "Top scorers"),
	}
}

func link(lang, href, ru, kz, en string) string {
	return fmt.Sprintf("<a href=\"%s\">%s</a>", href, L(lang, ru, kz, en))
}

func dateLoc(lang string, t time.Time) string {
	// ru — словесная дата; kz/en — числовая
	if lang == "ru" {
		return ruDate(t)
	}
	return t.Format("02.01.2006")
}

func formStr(form []string) string {
	if len(form) == 0 {
		return "—"
	}
	out := ""
	for _, f := range form {
		switch f {
		case "W":
			out += "В"
		case "D":
			out += "Н"
		case "L":
			out += "П"
		}
	}
	return out
}

func posName(lang, pos string) string {
	switch pos {
	case "ВРТ":
		return L(lang, "вратарь", "қақпашы", "goalkeeper")
	case "ЗАЩ":
		return L(lang, "защитник", "қорғаушы", "defender")
	case "ПЗ":
		return L(lang, "полузащитник", "жартылай қорғаушы", "midfielder")
	case "НАП":
		return L(lang, "нападающий", "шабуылшы", "forward")
	}
	return pos
}

// ord — английский порядковый суффикс (1st, 2nd, 3rd...).
func ord(n int) string {
	if n%100 >= 11 && n%100 <= 13 {
		return "th"
	}
	switch n % 10 {
	case 1:
		return "st"
	case 2:
		return "nd"
	case 3:
		return "rd"
	}
	return "th"
}

func absF(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
