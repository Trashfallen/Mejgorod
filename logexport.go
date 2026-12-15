package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"runtime"
	"time"
)

func (a *App) hLogOptions(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPut {
		var opts LogOptions
		if readJSON(r, &opts) != nil || !opts.valid() {
			writeErr(w, 400, "Укажите от 1 до 365 дней и от 1 до 1024 МБ")
			return
		}
		a.logSettingsMu.Lock()
		defer a.logSettingsMu.Unlock()
		if _, err := a.settings.Update(func(s *Settings) { s.Logs = opts }); err != nil {
			writeErr(w, 500, "Не удалось сохранить настройки журнала")
			return
		}
		a.logs.configureFiles(filepath.Join(a.paths.Data, "logs"), opts)
		a.logs.Add("app", "info", "Настройки журналов сохранены")
	}
	writeJSON(w, 200, a.settings.Get().Logs)
}

func writeLogText(w io.Writer, lines []LogLine) error {
	for _, l := range lines {
		if _, err := io.WriteString(w, l.text()); err != nil {
			return err
		}
	}
	return nil
}

// Только разрешенные поля. Не копируем settings.json, профили, URL,
// командную строку, конфиг ядра или содержимое каталога data.
func (a *App) diagnostics(w io.Writer, lines []LogLine) error {
	z := zip.NewWriter(w)
	log, err := z.Create("mejgorod.log")
	if err != nil {
		return err
	}
	if err = writeLogText(log, lines); err != nil {
		return err
	}
	report, err := z.Create("diagnostics.txt")
	if err != nil {
		return err
	}
	s := a.settings.Get()
	var warnings, failures int
	for _, l := range lines {
		switch l.Level {
		case "warning":
			warnings++
		case "error", "fatal":
			failures++
		}
	}
	_, err = fmt.Fprintf(report, "Mejgorod %s\r\nMihomo %s\r\n%s/%s\r\n%s\r\nСостояние ядра: %s\r\nTUN: %s / %s, strict-route=%v\r\nЗаписей: %d\r\nПредупреждений: %d\r\nОшибок: %d\r\n",
		appVersion, redactLog(a.CoreVersion()), runtime.GOOS, runtime.GOARCH, time.Now().Format(time.RFC3339), a.core.Status(), s.TunStack, s.TunRoute, s.StrictRoute, len(lines), warnings, failures)
	if err != nil {
		return err
	}
	return z.Close()
}

func (a *App) hLogExport(w http.ResponseWriter, r *http.Request) {
	ext := r.URL.Query().Get("format")
	lines, _ := a.logs.After(0)
	switch ext {
	case "log", "txt":
		var in struct {
			Seq []int64 `json:"seq"`
		}
		if err := readJSON(r, &in); err != nil || len(in.Seq) == 0 {
			writeErr(w, 400, "Нет записей для сохранения")
			return
		}
		selected := make(map[int64]bool, len(in.Seq))
		for _, id := range in.Seq {
			selected[id] = true
		}
		filtered := lines[:0]
		for _, l := range lines {
			if selected[l.Seq] {
				filtered = append(filtered, l)
			}
		}
		if len(filtered) != len(selected) {
			writeErr(w, 409, "Журнал обновился. Повторите сохранение")
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=Mejgorod."+ext)
		_ = writeLogText(w, filtered)
	case "zip":
		var buf bytes.Buffer
		if err := a.diagnostics(&buf, lines); err != nil {
			writeErr(w, 500, "Не удалось собрать архив")
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename=Mejgorod.zip")
		_, _ = w.Write(buf.Bytes())
	default:
		writeErr(w, 400, "Неизвестный формат")
	}
}
