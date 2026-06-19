package store

import (
	"database/sql"
	"time"
)

// Team — футбольный клуб лиги.
type Team struct {
	ID       int
	Name     string
	Short    string // монограмма для эмблемы, напр. "КАЙ"
	City     string
	Stadium  string
	Capacity int
	Founded  int
	Color    string // основной цвет клуба (hex)
	Slug     string
	Coach    string
}

// Player — игрок клуба.
type Player struct {
	ID          int
	TeamID      int
	Name        string
	Position    string // ВРТ / ЗАЩ / ПЗ / НАП
	Number      int
	Nationality string
	Age         int
	Goals       int
	Assists     int
	Apps        int
	// присоединённые поля
	TeamName  string
	TeamShort string
	TeamColor string
	TeamSlug  string
}

// Match — матч между двумя командами.
type Match struct {
	ID        int
	Round     int
	HomeID    int
	AwayID    int
	HomeScore sql.NullInt64
	AwayScore sql.NullInt64
	Date      time.Time
	Status    string // scheduled / live / finished
	Stadium   string
	// присоединённые поля
	Home *Team
	Away *Team
}

// Played сообщает, сыгран ли матч (есть счёт).
func (m Match) Played() bool { return m.Status == "finished" && m.HomeScore.Valid }

// NewsItem — новость лиги.
type NewsItem struct {
	ID          int
	Title       string
	Slug        string
	Category    string
	Excerpt     string
	Body        string
	Author      string
	Image       string // путь к фото, напр. /uploads/news/12.jpg (пусто — плейсхолдер)
	PublishedAt time.Time
}

// User — зарегистрированный пользователь.
type User struct {
	ID           int
	Email        string
	Name         string
	PasswordHash string
	Role         string // user / admin
	CreatedAt    time.Time
}

func (u User) IsAdmin() bool { return u.Role == "admin" }

// TicketType — категория билетов на конкретный матч.
type TicketType struct {
	ID       int
	MatchID  int
	Name     string
	Sector   string
	Price    int // в тенге
	Capacity int
	Sold     int
	Color    string
}

func (t TicketType) Available() int { return t.Capacity - t.Sold }

// Order — заказ (покупка билетов).
type Order struct {
	ID           int
	Code         string
	UserID       int
	MatchID      int
	TicketTypeID int
	Qty          int
	Total        int
	Status       string // paid / pending
	BuyerName    string
	CreatedAt    time.Time
	// присоединённые поля
	Match    *Match
	TypeName string
	Sector   string
	UserName string
	UserMail string
}

// StandingRow — строка турнирной таблицы (вычисляется из матчей).
type StandingRow struct {
	Pos    int
	Team   *Team
	Played int
	Won    int
	Drawn  int
	Lost   int
	GF     int
	GA     int
	GD     int
	Points int
	Form   []string // последние результаты: W / D / L
}
