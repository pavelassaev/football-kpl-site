package store

import (
	"database/sql"
	"fmt"
	"math/rand"
	"time"

	_ "modernc.org/sqlite"
)

// Store оборачивает соединение с базой данных.
type Store struct {
	DB *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS teams (
	id        INTEGER PRIMARY KEY AUTOINCREMENT,
	name      TEXT NOT NULL,
	short     TEXT NOT NULL,
	city      TEXT NOT NULL,
	stadium   TEXT NOT NULL,
	capacity  INTEGER NOT NULL,
	founded   INTEGER NOT NULL,
	color     TEXT NOT NULL,
	slug      TEXT NOT NULL UNIQUE,
	coach     TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS players (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	team_id     INTEGER NOT NULL REFERENCES teams(id),
	name        TEXT NOT NULL,
	position    TEXT NOT NULL,
	number      INTEGER NOT NULL,
	nationality TEXT NOT NULL,
	age         INTEGER NOT NULL,
	goals       INTEGER NOT NULL DEFAULT 0,
	assists     INTEGER NOT NULL DEFAULT 0,
	apps        INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS matches (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	round      INTEGER NOT NULL,
	home_id    INTEGER NOT NULL REFERENCES teams(id),
	away_id    INTEGER NOT NULL REFERENCES teams(id),
	home_score INTEGER,
	away_score INTEGER,
	date       DATETIME NOT NULL,
	status     TEXT NOT NULL DEFAULT 'scheduled',
	stadium    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS news (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	title        TEXT NOT NULL,
	slug         TEXT NOT NULL UNIQUE,
	category     TEXT NOT NULL,
	excerpt      TEXT NOT NULL,
	body         TEXT NOT NULL,
	author       TEXT NOT NULL,
	image        TEXT NOT NULL DEFAULT '',
	published_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	email         TEXT NOT NULL UNIQUE,
	name          TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	role          TEXT NOT NULL DEFAULT 'user',
	created_at    DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS ticket_types (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	match_id INTEGER NOT NULL REFERENCES matches(id),
	name     TEXT NOT NULL,
	sector   TEXT NOT NULL,
	price    INTEGER NOT NULL,
	capacity INTEGER NOT NULL,
	sold     INTEGER NOT NULL DEFAULT 0,
	color    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS orders (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	code           TEXT NOT NULL UNIQUE,
	user_id        INTEGER NOT NULL REFERENCES users(id),
	match_id       INTEGER NOT NULL REFERENCES matches(id),
	ticket_type_id INTEGER NOT NULL REFERENCES ticket_types(id),
	qty            INTEGER NOT NULL,
	total          INTEGER NOT NULL,
	status         TEXT NOT NULL DEFAULT 'paid',
	buyer_name     TEXT NOT NULL,
	created_at     DATETIME NOT NULL
);
`

// Open открывает соединение и инициализирует схему.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite: один писатель
	if _, err := db.Exec(schema); err != nil {
		return nil, fmt.Errorf("схема: %w", err)
	}
	// миграция для уже существующих баз без колонки image —
	// ошибка «duplicate column» игнорируется
	db.Exec(`ALTER TABLE news ADD COLUMN image TEXT NOT NULL DEFAULT ''`)
	return &Store{DB: db}, nil
}

func (s *Store) Close() error { return s.DB.Close() }

// IsSeeded проверяет, наполнена ли база.
func (s *Store) IsSeeded() bool {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM teams`).Scan(&n)
	return n > 0
}

// --- исходные данные команд ---

type seedTeam struct {
	name, short, city, stadium, color, coach string
	capacity, founded, strength               int
}

var seedTeams = []seedTeam{
	{"Кайрат", "КАЙ", "Алматы", "Центральный стадион", "#F5C518", "Рафаэл Уразбахтин", 23804, 1954, 92},
	{"Астана", "АСТ", "Астана", "Астана Арена", "#1FA0E0", "Григорий Бабаян", 30000, 2009, 90},
	{"Тобол", "ТОБ", "Костанай", "Центральный стадион", "#1B4DA0", "Милич Чурчич", 8323, 1967, 80},
	{"Актобе", "АКТ", "Актобе", "Центральный стадион им. Кобланды батыра", "#C8102E", "Андрей Тихонов", 13200, 1967, 78},
	{"Ордабасы", "ОРД", "Шымкент", "Стадион Кажымукан", "#0E5AA7", "Алексей Петрушин", 19500, 1998, 73},
	{"Жеңіс", "ЖЕН", "Астана", "Стадион Жеңіс", "#14306B", "Сергей Бабаян", 12350, 1964, 68},
	{"Атырау", "АТЫ", "Атырау", "Стадион Мунайши", "#2AA7DF", "Куаныш Бактыбаев", 8900, 1980, 60},
	{"Қызылжар", "ҚЫЗ", "Петропавл", "Стадион Карасай", "#1B8A4C", "Виктор Кумыков", 4800, 1968, 64},
	{"Елимай", "ЕЛІ", "Семей", "Стадион Спартак", "#B11226", "Дмитрий Огай", 8000, 1964, 66},
	{"Окжетпес", "ОКЖ", "Кокшетау", "Стадион Окжетпес", "#2BA3D6", "Талгат Байсуфинов", 5200, 1968, 58},
	{"Туран", "ТҰР", "Туркестан", "Стадион Туран", "#11998E", "Самат Смаков", 6000, 2012, 56},
	{"Кайсар", "ҚАЙ", "Кызылорда", "Стадион Гани Муратбаева", "#178A3A", "Бахтияр Байсеитов", 8000, 1968, 62},
	{"Ұлытау", "ҰЛЫ", "Караганда", "Стадион Шахтёр", "#E8731C", "Магжан Шотаев", 19000, 2023, 54},
	{"Жетысу", "ЖЕТ", "Талдыкорган", "Стадион Жетысу", "#2E8B3D", "Нурмат Мирзабаев", 5000, 1981, 57},
}

// положения и национальности для генерации составов
var positions = []string{"ВРТ", "ЗАЩ", "ЗАЩ", "ЗАЩ", "ПЗ", "ПЗ", "ПЗ", "НАП", "НАП"}
var firstNames = []string{"Аслан", "Данияр", "Тимур", "Алишер", "Марат", "Ислам", "Бекзат", "Нурлан", "Ерлан", "Жан", "Санжар", "Адильет", "Дамир", "Руслан", "Олжас", "Бауыржан", "Темирлан", "Артур", "Максат", "Диас", "Серик", "Канат", "Азамат", "Ермек"}
var lastNames = []string{"Чесноков", "Усенов", "Досов", "Жаксыбеков", "Биков", "Сейтжанов", "Абдрахманов", "Калмурзаев", "Турсынбек", "Оразбеков", "Муканов", "Ергешов", "Садыков", "Нуртаев", "Бекенов", "Исабеков", "Тулегенов", "Аманжолов", "Дюсембаев", "Каримов", "Жумабаев", "Сапаров", "Алибеков", "Маратов"}

// Seed наполняет базу демо-данными.
func (s *Store) Seed(adminHash, demoHash string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rng := rand.New(rand.NewSource(20260610)) // детерминированно

	// 1) команды
	teamIDs := make([]int, len(seedTeams))
	for i, t := range seedTeams {
		slug := slugify(t.name)
		res, err := tx.Exec(`INSERT INTO teams(name,short,city,stadium,capacity,founded,color,slug,coach)
			VALUES(?,?,?,?,?,?,?,?,?)`, t.name, t.short, t.city, t.stadium, t.capacity, t.founded, t.color, slug, t.coach)
		if err != nil {
			return fmt.Errorf("команда %s: %w", t.name, err)
		}
		id, _ := res.LastInsertId()
		teamIDs[i] = int(id)
	}

	// 2) игроки (по составу на команду; сила влияет на бомбардиров)
	usedNames := map[string]bool{}
	for i := range seedTeams {
		strength := seedTeams[i].strength
		num := 1
		for p := 0; p < 9; p++ {
			pos := positions[p]
			var name string
			for {
				name = firstNames[rng.Intn(len(firstNames))] + " " + lastNames[rng.Intn(len(lastNames))]
				if !usedNames[name] {
					usedNames[name] = true
					break
				}
			}
			apps := 12 + rng.Intn(6)
			goals, assists := 0, 0
			switch pos {
			case "НАП":
				goals = rng.Intn(strength/9) + (strength-50)/12
				assists = rng.Intn(5)
			case "ПЗ":
				goals = rng.Intn(strength / 22)
				assists = rng.Intn(6)
			case "ЗАЩ":
				goals = rng.Intn(2)
				assists = rng.Intn(3)
			}
			if goals < 0 {
				goals = 0
			}
			_, err := tx.Exec(`INSERT INTO players(team_id,name,position,number,nationality,age,goals,assists,apps)
				VALUES(?,?,?,?,?,?,?,?,?)`,
				teamIDs[i], name, pos, num, "Казахстан", 19+rng.Intn(15), goals, assists, apps)
			if err != nil {
				return fmt.Errorf("игрок: %w", err)
			}
			num++
		}
	}

	// 3) календарь матчей — круговой турнир (метод кругов)
	fixtures := roundRobin(len(seedTeams))
	start := time.Date(2026, 4, 11, 0, 0, 0, 0, time.UTC)
	finishedRounds := 9 // первые 9 туров сыграны
	for ri, round := range fixtures {
		roundNo := ri + 1
		matchDay := start.AddDate(0, 0, ri*7)
		for mi, pair := range round {
			home := teamIDs[pair[0]]
			away := teamIDs[pair[1]]
			homeT := seedTeams[pair[0]]
			kickoff := time.Date(matchDay.Year(), matchDay.Month(), matchDay.Day(), 16+(mi%3)*2, 0, 0, 0, time.UTC)
			if roundNo <= finishedRounds {
				hs, as := genScore(rng, homeT.strength, seedTeams[pair[1]].strength)
				_, err := tx.Exec(`INSERT INTO matches(round,home_id,away_id,home_score,away_score,date,status,stadium)
					VALUES(?,?,?,?,?,?, 'finished', ?)`, roundNo, home, away, hs, as, kickoff, homeT.stadium)
				if err != nil {
					return fmt.Errorf("матч: %w", err)
				}
			} else {
				res, err := tx.Exec(`INSERT INTO matches(round,home_id,away_id,date,status,stadium)
					VALUES(?,?,?,?, 'scheduled', ?)`, roundNo, home, away, kickoff, homeT.stadium)
				if err != nil {
					return fmt.Errorf("матч: %w", err)
				}
				// 4) билеты для предстоящих матчей
				mid, _ := res.LastInsertId()
				seedTickets(tx, int(mid), homeT.capacity)
			}
		}
	}

	// 5) новости
	if err := seedNews(tx); err != nil {
		return err
	}

	// 6) пользователи
	now := time.Now().UTC()
	if _, err := tx.Exec(`INSERT INTO users(email,name,password_hash,role,created_at) VALUES(?,?,?, 'admin', ?)`,
		"admin@qpl.kz", "Администратор", adminHash, now); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO users(email,name,password_hash,role,created_at) VALUES(?,?,?, 'user', ?)`,
		"fan@qpl.kz", "Болельщик", demoHash, now); err != nil {
		return err
	}

	return tx.Commit()
}

func seedTickets(tx *sql.Tx, matchID, cap int) {
	cats := []struct {
		name, sector, color string
		price, share        int
	}{
		{"Фан-сектор", "Сектор A · B", "#0a8f4f", 3000, 35},
		{"Центральная трибуна", "Сектор C · D", "#2a7de1", 6000, 45},
		{"VIP-ложа", "Сектор VIP", "#d9a40a", 15000, 8},
	}
	for _, c := range cats {
		capacity := cap * c.share / 100
		sold := capacity * (20 + matchID*7%55) / 100
		tx.Exec(`INSERT INTO ticket_types(match_id,name,sector,price,capacity,sold,color)
			VALUES(?,?,?,?,?,?,?)`, matchID, c.name, c.sector, c.price, capacity, sold, c.color)
	}
}

func seedNews(tx *sql.Tx) error {
	items := []NewsItem{
		{Title: "Астана укрепляет лидерство перед центральным матчем тура с Кайратом", Category: "Главное", Author: "Пресс-служба лиги",
			Excerpt: "Действующий чемпион выиграл пятый матч подряд и сохраняет отрыв на вершине таблицы.",
			Body:    "Столичный клуб продолжает уверенное выступление в нынешнем сезоне. В предстоящем туре команду ждёт принципиальная встреча с Кайратом — матч, который во многом определит расстановку сил в верхней части таблицы.\n\nГлавный тренер отметил хорошую форму игроков и готовность коллектива к решающему отрезку чемпионата."},
		{Title: "Тобол объявил о подписании нового нападающего", Category: "Трансферы", Author: "Отдел трансферов",
			Excerpt: "Костанайский клуб усилил линию атаки перед концовкой сезона.",
			Body:    "Тобол официально объявил о подписании нового форварда. Контракт рассчитан на два сезона. Руководство клуба рассчитывает, что новичок поможет команде в борьбе за еврокубковые места."},
		{Title: "Главный тренер Актобе — о борьбе за еврокубки", Category: "Интервью", Author: "Редакция",
			Excerpt: "Наставник команды рассказал о целях на оставшуюся часть чемпионата.",
			Body:    "В большом интервью главный тренер Актобе подвёл промежуточные итоги сезона и поделился планами на ключевые матчи. По его словам, команда ставит перед собой задачу попасть в зону еврокубков."},
		{Title: "Определены лучшие игроки месяца в Премьер-лиге", Category: "Лига", Author: "Пресс-служба лиги",
			Excerpt: "Названы обладатели индивидуальных наград по итогам игрового месяца.",
			Body:    "Экспертный совет лиги определил лучших игроков и тренера месяца. Награды получили футболисты, показавшие самую результативную и стабильную игру."},
		{Title: "Расписание центральных матчей следующего тура", Category: "Матчи", Author: "Пресс-служба лиги",
			Excerpt: "Болельщиков ждёт насыщенный игровой уикенд с несколькими дерби.",
			Body:    "Лига опубликовала расписание ближайшего тура. Центральным событием станет встреча лидеров, билеты на которую уже поступили в продажу."},
		{Title: "Рекорд посещаемости на матче в Шымкенте", Category: "Болельщикам", Author: "Редакция",
			Excerpt: "Домашняя игра Ордабасы собрала аншлаг на городском стадионе.",
			Body:    "Матч в Шымкенте установил рекорд посещаемости текущего сезона. Атмосфера на трибунах в очередной раз подтвердила высокий интерес болельщиков к отечественному футболу."},
	}
	base := time.Date(2026, 6, 9, 12, 0, 0, 0, time.UTC)
	for i, n := range items {
		_, err := tx.Exec(`INSERT INTO news(title,slug,category,excerpt,body,author,published_at)
			VALUES(?,?,?,?,?,?,?)`,
			n.Title, fmt.Sprintf("news-%d", i+1), n.Category, n.Excerpt, n.Body, n.Author, base.AddDate(0, 0, -i))
		if err != nil {
			return fmt.Errorf("новость: %w", err)
		}
	}
	return nil
}

// genScore генерирует правдоподобный счёт с учётом силы команд и фактора своего поля.
func genScore(rng *rand.Rand, homeStr, awayStr int) (int, int) {
	diff := float64(homeStr-awayStr)/14.0 + 0.45 // бонус домашнего поля
	hExp := 1.25 + diff*0.18
	aExp := 1.15 - diff*0.18
	return poisson(rng, hExp), poisson(rng, aExp)
}

func poisson(rng *rand.Rand, lambda float64) int {
	if lambda < 0.2 {
		lambda = 0.2
	}
	L := expNeg(lambda)
	k, p := 0, 1.0
	for {
		k++
		p *= rng.Float64()
		if p <= L {
			return k - 1
		}
		if k > 8 {
			return 4
		}
	}
}

func expNeg(x float64) float64 {
	// e^-x через ряд (достаточно для генерации)
	sum, term := 1.0, 1.0
	for i := 1; i < 30; i++ {
		term *= -x / float64(i)
		sum += term
	}
	if sum < 0 {
		return 0.0001
	}
	return sum
}

// roundRobin строит расписание кругового турнира (метод кругов).
func roundRobin(n int) [][][2]int {
	teams := make([]int, n)
	for i := range teams {
		teams[i] = i
	}
	rounds := n - 1
	half := n / 2
	var schedule [][][2]int
	for r := 0; r < rounds; r++ {
		var round [][2]int
		for i := 0; i < half; i++ {
			a := teams[i]
			b := teams[n-1-i]
			// чередуем дом/гости для разнообразия
			if (r+i)%2 == 0 {
				round = append(round, [2]int{a, b})
			} else {
				round = append(round, [2]int{b, a})
			}
		}
		schedule = append(schedule, round)
		// ротация (первый на месте)
		last := teams[n-1]
		copy(teams[2:], teams[1:n-1])
		teams[1] = last
	}
	return schedule
}

func slugify(name string) string {
	m := map[rune]string{
		'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh",
		'з': "z", 'и': "i", 'й': "i", 'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o",
		'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "h", 'ц': "ts",
		'ч': "ch", 'ш': "sh", 'щ': "sch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu",
		'я': "ya", 'қ': "q", 'ұ': "u", 'ү': "u", 'і': "i", 'ң': "ng", 'ғ': "g", 'ә': "a",
		'ө': "o", 'һ': "h", ' ': "-",
	}
	out := ""
	for _, r := range []rune(toLower(name)) {
		if v, ok := m[r]; ok {
			out += v
		} else if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			out += string(r)
		}
	}
	return out
}

func toLower(s string) string {
	r := []rune(s)
	for i, c := range r {
		if c >= 'А' && c <= 'Я' {
			r[i] = c + 32
		} else if c == 'Ё' {
			r[i] = 'ё'
		} else if c >= 'A' && c <= 'Z' {
			r[i] = c + 32
		}
	}
	return string(r)
}
