package web

import (
	"strconv"
	"strings"

	"qpl/internal/store"
)

// ============================================================================
//  NLU: разбор сообщения пользователя в намерение + сущности.
// ============================================================================

type entities struct {
	Teams   []*store.Team
	Players []*store.Player
	Qty     int
}

type parsed struct {
	Lang   string
	Intent string
	Ent    entities
}

// parse — полный разбор сообщения.
// Язык ответа всегда совпадает с языком интерфейса сайта (переключатель RU/KZ/EN),
// чтобы бот не «прыгал» между языками от слова к слову.
func (s *Server) parse(raw, ui string, ctx *chatCtx) parsed {
	lang := ui
	if !validLang(lang) {
		lang = "ru"
	}
	norm := normalize(raw)
	toks := strings.Fields(norm)

	teams := s.extractTeams(toks)
	players := s.extractPlayers(toks)
	qty := extractQty(toks)
	intent := classify(norm, teams, players)

	return parsed{Lang: lang, Intent: intent, Ent: entities{Teams: teams, Players: players, Qty: qty}}
}

// normalize приводит текст к нижнему регистру и убирает пунктуацию.
func normalize(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9',
			r >= 'а' && r <= 'я', r == 'ё',
			r == 'ә', r == 'ғ', r == 'қ', r == 'ң', r == 'ө', r == 'ұ', r == 'ү', r == 'һ', r == 'і':
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	return strings.TrimSpace(b.String())
}

// levenshtein — расстояние редактирования (для устойчивости к опечаткам).
func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev := make([]int, lb+1)
	cur := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min3(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[lb]
}

func min3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}

// fuzzyEq — равенство слов с допуском на опечатки в зависимости от длины.
func fuzzyEq(token, target string) bool {
	if token == target {
		return true
	}
	lt := len([]rune(target))
	if lt < 4 {
		return false // короткие слова — только точное совпадение
	}
	thr := 1
	if lt >= 7 {
		thr = 2
	}
	return levenshtein(token, target) <= thr
}

// extractTeams ищет команды по названию, монограмме или латинскому slug (с опечатками).
func (s *Server) extractTeams(tokens []string) []*store.Team {
	teams, err := s.st.AllTeams()
	if err != nil {
		return nil
	}
	var found []*store.Team
	seen := map[int]bool{}
	for _, tok := range tokens {
		for _, t := range teams {
			if seen[t.ID] {
				continue
			}
			name := strings.ToLower(t.Name)
			short := strings.ToLower(t.Short)
			slug := strings.ToLower(t.Slug)
			if fuzzyEq(tok, name) || tok == short || fuzzyEq(tok, slug) {
				found = append(found, t)
				seen[t.ID] = true
			}
		}
	}
	return found
}

// extractPlayers ищет игроков по фамилии (последнее слово имени) с допуском на опечатки.
func (s *Server) extractPlayers(tokens []string) []*store.Player {
	players, err := s.st.AllPlayersJoined()
	if err != nil {
		return nil
	}
	var found []*store.Player
	seen := map[int]bool{}
	for _, tok := range tokens {
		if len([]rune(tok)) < 4 {
			continue
		}
		for _, p := range players {
			if seen[p.ID] {
				continue
			}
			parts := strings.Fields(strings.ToLower(p.Name))
			last := parts[len(parts)-1]
			first := parts[0]
			if fuzzyEq(tok, last) || fuzzyEq(tok, first) {
				found = append(found, p)
				seen[p.ID] = true
			}
		}
	}
	return found
}

func extractQty(tokens []string) int {
	words := map[string]int{
		"один": 1, "одного": 1, "два": 2, "две": 2, "три": 3, "четыре": 4, "пять": 5, "шесть": 6,
		"бір": 1, "екі": 2, "үш": 3, "төрт": 4, "бес": 5, "алты": 6,
		"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6,
	}
	for _, tok := range tokens {
		if n, err := strconv.Atoi(tok); err == nil && n >= 1 && n <= 6 {
			return n
		}
		if n, ok := words[tok]; ok {
			return n
		}
	}
	return 0
}

// ---------- Классификация намерений ----------

// Ключевые слова намерений (мультиязычные, проверяются как подстроки).
var intentKeywords = map[string][]string{
	"greeting": {"привет", "здравств", "салам", "сәлем", "добры", "hello", "hi ", "ассал", "hey"},
	"thanks":   {"спасибо", "благодар", "рахмет", "рақмет", "thanks", "thank"},
	"standings": {"табл", "место", "позиц", "очк", "ұпай", "кесте", "орын", "standing", "table",
		"турнир", "лидер", "чемпион"},
	"scorers": {"бомбардир", "голы", "голов", "забил", "снайпер", "голшы", "scorer", "топ игрок"},
	"nextmatch": {"матч", "ойын", "когда", "қашан", "календар", "расписан", "следующ", "келес",
		"ближайш", "ойнайды", "играет", "сыгра", "соперник", "қарсылас", "fixture", "when", "schedule"},
	"tickets": {"билет", "цена", "баға", "стоит", "стоим", "қанша тұр", "price", "ticket", "ложа",
		"трибун", "сектор", "купить", "сатып", "buy", "брон"},
	"howbuy":  {"как купить", "как оплат", "оплат", "төле", "how to buy", "қалай", "как заказ"},
	"account": {"регистр", "тіркел", "войти", "кіру", "логин", "аккаунт", "кабинет", "профиль",
		"login", "register", "sign in", "пароль"},
	"club":    {"клуб", "команд", "состав", "құрам", "стадион", "тренер", "бапкер", "город", "қала", "clubs"},
	"news":    {"новост", "жаңалық", "news", "событ"},
	"compare": {"сравн", "салыстыр", "versus", " vs ", "против", "лучше", "жақсы", "сильнее", "compare", "круче"},
	"predict": {"фаворит", "прогноз", "болжам", "выигра", "победит", "побед", "жеңеді", "кто сильн",
		"favorite", "favourite", "who win", "wins", "шанс", "chance", "предскаж", "исход", "ставк"},
	"help": {"кто ты", "что ты", "что умеешь", "помощ", "көмек", "умеешь", "о сайте", "что за сайт",
		"ассистент", "бот", "help", "о проект"},
}

func classify(norm string, teams []*store.Team, players []*store.Player) string {
	hasCompare := containsAny(norm, intentKeywords["compare"]...)
	hasPredict := containsAny(norm, intentKeywords["predict"]...)

	// Сильные правила на основе сущностей
	if len(players) >= 2 && hasCompare {
		return "comparePlayers"
	}
	if len(teams) >= 2 && hasPredict {
		return "predict"
	}
	if len(teams) >= 2 && hasCompare {
		return "compareTeams"
	}
	if hasPredict && len(teams) >= 1 {
		return "predict"
	}

	// Бытовые фразы / поддакивания (если в сообщении нет упоминания команд/игроков)
	if len(teams) == 0 && len(players) == 0 && isSmalltalk(norm) {
		return "smalltalk"
	}

	// Оценка по ключевым словам
	best, bestScore := "", 0
	order := []string{"greeting", "thanks", "tickets", "howbuy", "account", "standings",
		"scorers", "nextmatch", "news", "club", "help"}
	for _, intent := range order {
		score := 0
		for _, kw := range intentKeywords[intent] {
			if strings.Contains(norm, kw) {
				score++
			}
		}
		if score > bestScore {
			bestScore, best = score, intent
		}
	}
	if bestScore > 0 {
		return best
	}

	// Без ключевых слов: если упомянута команда — расскажем о клубе; игрок — об игроке
	if len(players) >= 1 {
		return "playerInfo"
	}
	if len(teams) >= 1 {
		return "club"
	}
	return "fallback"
}

// smalltalkExact — короткие реплики-поддакивания, которые целиком составляют сообщение.
var smalltalkExact = map[string]bool{
	"ок": true, "окей": true, "оке": true, "окай": true, "ладно": true, "хорошо": true, "хорош": true,
	"понятно": true, "понял": true, "поняла": true, "ясно": true, "ага": true, "угу": true, "да": true,
	"нет": true, "норм": true, "нормально": true, "класс": true, "супер": true, "отлично": true,
	"круто": true, "здорово": true, "давай": true, "договорились": true, "принято": true,
	"жаксы": true, "жақсы": true, "жарайды": true, "түсінікті": true, "тусиникти": true, "иә": true, "жоқ": true,
	"ok": true, "okay": true, "okey": true, "fine": true, "good": true, "nice": true, "cool": true,
	"great": true, "alright": true, "yes": true, "no": true, "yeah": true, "yep": true,
}

// isSmalltalk распознаёт бытовые фразы: поддакивания и вопросы «как дела».
func isSmalltalk(norm string) bool {
	if smalltalkExact[norm] {
		return true
	}
	howAreYou := []string{"как дела", "как ты", "как сам", "как настроение", "что делаешь", "чем занят",
		"как жизнь", "калайсын", "қалайсың", "калай", "how are you", "whats up", "how do you do"}
	return containsAny(norm, howAreYou...)
}
