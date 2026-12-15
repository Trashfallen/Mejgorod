package main

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type LogLine struct {
	Date  string `json:"date"`
	Hint  string `json:"hint,omitempty"`
	Seq   int64  `json:"seq"`
	Time  string `json:"time"`
	Level string `json:"level"` // debug | info | warning | error
	Src   string `json:"src"`   // core | app
	Msg   string `json:"msg"`
}

// LogBuf - кольцевой буфер логов ядра и программы для вкладки «Логи».
type LogBuf struct {
	disk  *logFiles
	mu    sync.Mutex
	lines []LogLine
	seq   int64
	max   int
}

func newLogBuf(max int) *LogBuf { return &LogBuf{max: max} }

func (b *LogBuf) Add(src, level, msg string) {
	msg = redactLog(msg)
	var hint string
	if level == "warning" || level == "error" || level == "fatal" {
		hint = logHint(msg)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	b.seq++
	line := LogLine{Seq: b.seq, Date: now.Format("2006-01-02"), Time: now.Format("15:04:05"), Level: level, Src: src, Msg: msg, Hint: hint}
	b.lines = append(b.lines, line)
	if len(b.lines) > b.max {
		b.lines[0] = LogLine{}
		b.lines = b.lines[1:]
	}
	if b.disk != nil {
		b.disk.append(now, line)
	}
}

func (b *LogBuf) After(seq int64) ([]LogLine, int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []LogLine{}
	for _, l := range b.lines {
		if l.Seq > seq {
			out = append(out, l)
		}
	}
	return out, b.seq
}

func (b *LogBuf) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = nil
}

// CoreErrorsSince - последние ошибки ядра после seq, для текста ошибки подключения.
func (b *LogBuf) CoreErrorsSince(seq int64, n int) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var msgs []string
	for _, l := range b.lines {
		if l.Seq > seq && l.Src == "core" && (l.Level == "error" || l.Level == "fatal" || l.Level == "warning") {
			msgs = append(msgs, l.Msg)
		}
	}
	if len(msgs) > n {
		msgs = msgs[len(msgs)-n:]
	}
	return strings.Join(msgs, "; ")
}

func (b *LogBuf) Seq() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.seq
}

// Формат логов mihomo: time="..." level=info msg="..."
var coreLogRe = regexp.MustCompile(`^time="[^"]*" level=(\w+) msg=("(?:[^"\\]|\\.)*"|\S*)`)

func parseCoreLine(s string) (level, msg string) {
	m := coreLogRe.FindStringSubmatch(s)
	if m == nil {
		// не строка логгера: паника, вывод -t и т.п.
		return "raw", s
	}
	level, msg = m[1], m[2]
	if strings.HasPrefix(msg, `"`) {
		if u, err := strconv.Unquote(msg); err == nil {
			msg = u
		}
	}
	if level == "warn" {
		level = "warning"
	}
	return level, msg
}
