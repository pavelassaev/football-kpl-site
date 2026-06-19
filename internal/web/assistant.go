package web

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ============================================================================
//  Виртуальный помощник «Дос» — умное офлайн-ядро (без внешних ИИ-сервисов).
//
//  Возможности:
//   • понимание естественного языка с устойчивостью к опечаткам (Левенштейн);
//   • автоопределение языка вопроса и ответ на нём (RU / KZ / EN);
//   • извлечение сущностей: команды, игроки, числа;
//   • память диалога (follow-up вопросы вроде «а когда он играет?»);
//   • аналитика: прогноз матча (модель Пуассона), сравнение команд и игроков;
//   • помощь с выбором и покупкой билета;
//   • контекстные кнопки-подсказки.
//  Всё работает на сервере на основе данных из БД — бесплатно и без интернета.
// ============================================================================

type assistantReq struct {
	Message string `json:"message"`
}

type assistantResp struct {
	Reply string   `json:"reply"`
	Chips []string `json:"chips,omitempty"`
	Lang  string   `json:"lang,omitempty"`
}

// chatMsg — одна реплика истории диалога (для режима LLM).
type chatMsg struct {
	Role string // "user" | "model"
	Text string
}

// chatCtx — память одного диалога (последние упомянутые сущности + история).
type chatCtx struct {
	Teams   []int
	Players []int
	MatchID int
	Intent  string
	History []chatMsg
	Updated time.Time
}

type chatStore struct {
	mu sync.Mutex
	m  map[string]*chatCtx
}

func newChatStore() *chatStore { return &chatStore{m: map[string]*chatCtx{}} }

func (cs *chatStore) get(id string) *chatCtx {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	c, ok := cs.m[id]
	if !ok {
		c = &chatCtx{}
		cs.m[id] = c
	}
	// лёгкая очистка старых сессий
	if len(cs.m) > 500 {
		for k, v := range cs.m {
			if time.Since(v.Updated) > time.Hour {
				delete(cs.m, k)
			}
		}
	}
	return c
}

const chatCookie = "qpl_chat"

func (s *Server) chatContext(w http.ResponseWriter, r *http.Request) *chatCtx {
	var id string
	if c, err := r.Cookie(chatCookie); err == nil && c.Value != "" {
		id = c.Value
	} else {
		b := make([]byte, 12)
		rand.Read(b)
		id = hex.EncodeToString(b)
		http.SetCookie(w, &http.Cookie{
			Name: chatCookie, Value: id, Path: "/", MaxAge: 7 * 24 * 3600, SameSite: http.SameSiteLaxMode,
		})
	}
	return s.chat.get(id)
}

// POST /assistant — главный обработчик помощника.
func (s *Server) handleAssistant(w http.ResponseWriter, r *http.Request) {
	var req assistantReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ctx := s.chatContext(w, r)
	uiLang := currentLang(r)

	raw := strings.TrimSpace(req.Message)
	p := s.parse(raw, uiLang, ctx)

	// Подсказки-кнопки всегда формирует офлайн-движок (быстро и по контексту).
	reply, chips := s.respond(p, raw, ctx)

	// Если задан ключ Gemini — пробуем умный ответ нейросети; при любой ошибке
	// остаётся уже готовый офлайн-ответ (graceful fallback).
	if s.geminiKey != "" && raw != "" {
		if smart, err := s.geminiReply(p.Lang, ctx, raw); err == nil && strings.TrimSpace(smart) != "" {
			reply = smart
		}
	}

	// обновляем память диалога
	ctx.Intent = p.Intent
	ctx.Updated = time.Now()
	if len(p.Ent.Teams) > 0 {
		ids := make([]int, 0, len(p.Ent.Teams))
		for _, t := range p.Ent.Teams {
			ids = append(ids, t.ID)
		}
		ctx.Teams = ids
	}
	if len(p.Ent.Players) > 0 {
		ids := make([]int, 0, len(p.Ent.Players))
		for _, pl := range p.Ent.Players {
			ids = append(ids, pl.ID)
		}
		ctx.Players = ids
	}
	// история (ограничиваем 8 последними репликами)
	if raw != "" {
		ctx.History = append(ctx.History, chatMsg{Role: "user", Text: raw}, chatMsg{Role: "model", Text: stripHTML(reply)})
		if len(ctx.History) > 8 {
			ctx.History = ctx.History[len(ctx.History)-8:]
		}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(assistantResp{Reply: reply, Chips: chips, Lang: p.Lang})
}

// ---------- Локализация ответов ----------

// L возвращает строку на нужном языке (ru — базовый; пустые kz/en падают на ru).
func L(lang, ru, kz, en string) string {
	switch lang {
	case "kz":
		if kz != "" {
			return kz
		}
	case "en":
		if en != "" {
			return en
		}
	}
	return ru
}

// ---------- Утилиты ----------

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// ---------- Мелкие помощники ----------

func signedInt(n int) string {
	if n > 0 {
		return fmt.Sprintf("+%d", n)
	}
	return fmt.Sprintf("%d", n)
}

func ruWeekdayName(t time.Time) string {
	names := map[time.Weekday]string{
		time.Monday: "понедельник", time.Tuesday: "вторник", time.Wednesday: "среда",
		time.Thursday: "четверг", time.Friday: "пятница", time.Saturday: "суббота",
		time.Sunday: "воскресенье",
	}
	return names[t.Weekday()]
}
