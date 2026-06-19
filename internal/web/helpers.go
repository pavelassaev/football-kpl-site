package web

import (
	"fmt"
	"html/template"
	"strings"
	"time"
)

var ruMonths = [...]string{"", "января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря"}
var ruMonthsShort = [...]string{"", "янв", "фев", "мар", "апр", "май", "июн",
	"июл", "авг", "сен", "окт", "ноя", "дек"}
var ruWeekdays = map[time.Weekday]string{
	time.Monday: "Пн", time.Tuesday: "Вт", time.Wednesday: "Ср", time.Thursday: "Чт",
	time.Friday: "Пт", time.Saturday: "Сб", time.Sunday: "Вс",
}

func funcMap() template.FuncMap {
	return template.FuncMap{
		"ruDate":      ruDate,
		"ruDateShort": ruDateShort,
		"ruWeekday":   func(t time.Time) string { return ruWeekdays[t.Weekday()] },
		"ruTime":      func(t time.Time) string { return t.Format("15:04") },
		"money":       money,
		"num":         num,
		"signed":      func(n int) string { if n > 0 { return fmt.Sprintf("+%d", n) }; return fmt.Sprintf("%d", n) },
		"isoLocal":    func(t time.Time) string { return t.Format("2006-01-02T15:04") },
		"lower":       strings.ToLower,
		"add":         func(a, b int) int { return a + b },
		"sub":         func(a, b int) int { return a - b },
		"paras":       func(s string) []string { return strings.Split(strings.TrimSpace(s), "\n\n") },
		"pct":         func(a, b int) int { if b == 0 { return 0 }; return a * 100 / b },
		"darkText":    darkText,
		"seq":         seq,
		"dict":        dict,
		"crestStyle":  crestStyle,
	}
}

// dict собирает map для передачи нескольких значений в шаблон-партиал.
func dict(pairs ...any) map[string]any {
	m := make(map[string]any, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		key, _ := pairs[i].(string)
		m[key] = pairs[i+1]
	}
	return m
}

// crestStyle формирует inline-стиль для эмблемы команды по её цвету.
func crestStyle(hex string) template.CSS {
	style := "--c:" + hex
	if darkText(hex) {
		style += "; color:#15161a"
	}
	return template.CSS(style)
}

func ruDate(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), ruMonths[t.Month()], t.Year())
}

func ruDateShort(t time.Time) string {
	return fmt.Sprintf("%d %s", t.Day(), ruMonthsShort[t.Month()])
}

// money форматирует тенге с разделителем тысяч: 15000 -> "15 000 ₸".
func money(n int) string {
	return num(n) + " ₸"
}

func num(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ' ')
		}
		out = append(out, c)
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

// darkText определяет, нужен ли тёмный текст на цветном фоне (для жёлтых эмблем).
func darkText(hex string) bool {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return false
	}
	r := hexByte(hex[0:2])
	g := hexByte(hex[2:4])
	b := hexByte(hex[4:6])
	lum := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b))
	return lum > 165
}

func hexByte(s string) int {
	var v int
	fmt.Sscanf(s, "%x", &v)
	return v
}

func seq(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}
