package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// ============================================================================
//  Опциональная интеграция с Google Gemini (бесплатный тариф).
//
//  Включается, если задана переменная окружения GEMINI_API_KEY. Тогда помощник
//  «Дос» отвечает настоящей нейросетью, опираясь на актуальные данные из БД
//  (таблица, матчи, бомбардиры, билеты) — это RAG: модель + ваши данные.
//  Без ключа всё работает на офлайн-движке, поэтому проект не зависит от сети.
//
//  Как получить бесплатный ключ:
//    1. Откройте https://aistudio.google.com/app/apikey
//    2. Войдите в Google-аккаунт, нажмите «Create API key».
//    3. Запустите сервер с ключом:
//         PowerShell:  $env:GEMINI_API_KEY="ВАШ_КЛЮЧ"; go run .
//         Linux/macOS: GEMINI_API_KEY=ВАШ_КЛЮЧ go run .
// ============================================================================

const geminiDefaultModel = "gemini-2.0-flash"

// geminiModelName — модель из переменной GEMINI_MODEL или по умолчанию.
func geminiModelName() string {
	if m := strings.TrimSpace(os.Getenv("GEMINI_MODEL")); m != "" {
		return m
	}
	return geminiDefaultModel
}

// geminiReply строит запрос с контекстом из БД и историей диалога и
// возвращает ответ модели (HTML с простыми тегами <b>/<a>).
func (s *Server) geminiReply(lang string, cc *chatCtx, userMsg string) (string, error) {
	sys := s.buildSystemPrompt(lang)

	// собираем содержимое: системная инструкция + история + новый вопрос
	var contents []geminiContent
	for _, m := range cc.History {
		contents = append(contents, geminiContent{
			Role:  m.Role,
			Parts: []geminiPart{{Text: m.Text}},
		})
	}
	contents = append(contents, geminiContent{
		Role:  "user",
		Parts: []geminiPart{{Text: userMsg}},
	})

	reqBody := geminiRequest{
		SystemInstruction: &geminiContent{Parts: []geminiPart{{Text: sys}}},
		Contents:          contents,
		GenerationConfig: &geminiGenConfig{
			Temperature:     0.6,
			MaxOutputTokens: 600,
		},
	}
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s",
		geminiModelName(), s.geminiKey)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		log.Printf("[Дос/Gemini] сеть: %v", err)
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 600))
		log.Printf("[Дос/Gemini] статус %d от модели %q: %s", resp.StatusCode, geminiModelName(), strings.TrimSpace(string(body)))
		return "", fmt.Errorf("gemini status %d", resp.StatusCode)
	}

	var gr geminiResponse
	if err := json.NewDecoder(resp.Body).Decode(&gr); err != nil {
		return "", err
	}
	if len(gr.Candidates) == 0 || len(gr.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("gemini: пустой ответ")
	}
	out := strings.TrimSpace(gr.Candidates[0].Content.Parts[0].Text)
	return sanitizeLLM(out), nil
}

// buildSystemPrompt формирует системную инструкцию с актуальными данными лиги.
func (s *Server) buildSystemPrompt(lang string) string {
	langName := map[string]string{"ru": "русском", "kz": "казахском", "en": "английском"}[lang]
	if langName == "" {
		langName = "русском"
	}

	var b strings.Builder
	b.WriteString("Ты — «Дос», виртуальный помощник сайта Премьер-лиги Казахстана (QPL). ")
	b.WriteString("Отвечай вежливо, официально, на «вы», кратко и по делу. ")
	b.WriteString(fmt.Sprintf("Отвечай СТРОГО на %s языке независимо от языка вопроса. ", langName))
	b.WriteString("Используй ТОЛЬКО приведённые ниже данные лиги; не выдумывай факты, которых нет. ")
	b.WriteString("Если данных не хватает — честно скажи об этом и предложи раздел сайта. ")
	b.WriteString("Можно использовать простые HTML-теги <b> и ссылки <a href=\"/...\">. ")
	b.WriteString("Доступные разделы: /standings (таблица), /matches (матчи), /clubs (клубы), /scorers (бомбардиры), /news (новости), /tickets (билеты), /account (личный кабинет).\n\n")

	// Турнирная таблица
	if rows, err := s.st.Standings(); err == nil {
		b.WriteString("ТУРНИРНАЯ ТАБЛИЦА (место | команда | И | О | РМ | форма):\n")
		for _, r := range rows {
			b.WriteString(fmt.Sprintf("%d | %s | %d | %d | %s | %s\n",
				r.Pos, r.Team.Name, r.Played, r.Points, signedInt(r.GD), formStr(r.Form)))
		}
		b.WriteString("\n")
	}

	// Ближайшие матчи
	if up, err := s.st.UpcomingMatches(6); err == nil && len(up) > 0 {
		b.WriteString("БЛИЖАЙШИЕ МАТЧИ:\n")
		for _, m := range up {
			b.WriteString(fmt.Sprintf("Тур %d: %s — %s, %s %s, стадион «%s» (%s). id=%d\n",
				m.Round, m.Home.Name, m.Away.Name, ruDate(m.Date), m.Date.Format("15:04"), m.Stadium, m.Home.City, m.ID))
		}
		b.WriteString("\n")
	}

	// Последние результаты
	if rec, err := s.st.RecentMatches(6); err == nil && len(rec) > 0 {
		b.WriteString("ПОСЛЕДНИЕ РЕЗУЛЬТАТЫ:\n")
		for _, m := range rec {
			b.WriteString(fmt.Sprintf("%s %d:%d %s\n", m.Home.Name, m.HomeScore.Int64, m.AwayScore.Int64, m.Away.Name))
		}
		b.WriteString("\n")
	}

	// Бомбардиры
	if sc, err := s.st.TopScorers(8); err == nil && len(sc) > 0 {
		b.WriteString("БОМБАРДИРЫ (игрок | клуб | голы | пас):\n")
		for _, p := range sc {
			b.WriteString(fmt.Sprintf("%s | %s | %d | %d\n", p.Name, p.TeamName, p.Goals, p.Assists))
		}
		b.WriteString("\n")
	}

	// Билеты на ближайший матч
	if up, err := s.st.MatchesWithTickets(1); err == nil && len(up) > 0 {
		m := up[0]
		if types, err := s.st.TicketTypesByMatch(m.ID); err == nil && len(types) > 0 {
			b.WriteString(fmt.Sprintf("БИЛЕТЫ на матч %s — %s (ссылка /tickets/%d):\n", m.Home.Name, m.Away.Name, m.ID))
			for _, t := range types {
				b.WriteString(fmt.Sprintf("%s — %d ₸ (свободно %d)\n", t.Name, t.Price, t.Available()))
			}
			b.WriteString("\n")
		}
	}

	b.WriteString("Покупка билета: раздел /tickets → выбрать матч и категорию → войти/зарегистрироваться → оплата (прототип, тестовая карта 4242 4242 4242 4242). Билет с QR появляется в /account.\n")
	return b.String()
}

// ---------- Типы Gemini API ----------

type geminiPart struct {
	Text string `json:"text"`
}
type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}
type geminiGenConfig struct {
	Temperature     float64 `json:"temperature"`
	MaxOutputTokens int     `json:"maxOutputTokens"`
}
type geminiRequest struct {
	SystemInstruction *geminiContent   `json:"systemInstruction,omitempty"`
	Contents          []geminiContent  `json:"contents"`
	GenerationConfig  *geminiGenConfig `json:"generationConfig,omitempty"`
}
type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []geminiPart `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

// ---------- Очистка текста ----------

// stripHTML убирает теги (для записи в историю в чистом виде).
func stripHTML(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// sanitizeLLM убирает обёртки markdown-кодоблоков, если модель их добавила.
func sanitizeLLM(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```html")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}
