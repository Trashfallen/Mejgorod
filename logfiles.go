package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type LogOptions struct {
	Enabled bool `json:"enabled"`
	Days    int  `json:"days"`
	MaxMB   int  `json:"maxMB"`
}

func (o LogOptions) valid() bool {
	return o.Days >= 1 && o.Days <= 365 && o.MaxMB >= 1 && o.MaxMB <= 1024
}

var managedLog = regexp.MustCompile(`^mejgorod-\d{8}-\d+\.log$`)

// Доступ под блокировкой LogBuf. Резервируем место на целый сегмент
// при открытии, чтобы не сканировать каталог для каждой записи.
type logFiles struct {
	dir           string
	opts          LogOptions
	file          *os.File
	day           string
	size, segment int64
	timer         *time.Timer
	problem       string
}

func (d *logFiles) close() {
	if d.file != nil {
		if err := d.file.Close(); err != nil {
			d.problem = "Не удалось закрыть файл журнала"
		}
		d.file = nil
	}
}
func (d *logFiles) prune(now time.Time, reserve int64) error {
	entries, err := os.ReadDir(d.dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var files []os.FileInfo
	for _, entry := range entries {
		if !managedLog.MatchString(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		files = append(files, info)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime().After(files[j].ModTime()) })
	cutoff := now.AddDate(0, 0, -d.opts.Days)
	limit := int64(d.opts.MaxMB) << 20
	for _, f := range files {
		if f.ModTime().Before(cutoff) || reserve+f.Size() > limit {
			if err := os.Remove(filepath.Join(d.dir, f.Name())); err != nil {
				return err
			}
		} else {
			reserve += f.Size()
		}
	}
	return nil
}

func (d *logFiles) open(now time.Time) error {
	if err := os.MkdirAll(d.dir, 0700); err != nil {
		return err
	}
	if err := d.prune(now, d.segment); err != nil {
		return err
	}
	d.day = now.Format("20060102")
	d.size = 0
	var err error
	d.file, err = os.CreateTemp(d.dir, "mejgorod-"+d.day+"-*.log")
	return err
}
func (d *logFiles) append(now time.Time, l LogLine) {
	if !d.opts.Enabled || d.problem != "" {
		return
	}
	text := l.text()
	if int64(len(text)) > d.segment {
		text = strings.ToValidUTF8(text[:d.segment-32], "") + "... [сокращено]\r\n"
	}
	if d.file == nil || d.size+int64(len(text)) > d.segment || d.day != now.Format("20060102") {
		d.close()
		if err := d.open(now); err != nil {
			d.problem = "Не удалось открыть журнал или очистить старые файлы. Проверьте data/logs и сохраните настройки повторно"
			return
		}
	}
	n, err := d.file.WriteString(text)
	d.size += int64(n)
	if err != nil {
		d.close()
		d.problem = "Не удалось записать журнал. Проверьте свободное место и сохраните настройки повторно"
	}
}

func (b *LogBuf) configureFiles(dir string, o LogOptions) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopFilesLocked()
	d := &logFiles{dir: dir, opts: o, segment: min(int64(o.MaxMB)<<18, 5<<20)}
	b.disk = d
	if err := d.prune(time.Now(), 0); err != nil {
		d.problem = "Не удалось очистить старые файлы в data/logs"
	}
	d.timer = time.AfterFunc(time.Hour, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.disk != d {
			return
		}
		now := time.Now()
		if d.file != nil && now.Format("20060102") != d.day {
			d.close()
		}
		if err := d.prune(now, 0); err != nil {
			d.problem = "Не удалось очистить старые файлы в data/logs"
		}
		d.timer.Reset(time.Hour)
	})
	return d.problem
}
func (b *LogBuf) stopFilesLocked() {
	if b.disk != nil {
		b.disk.timer.Stop()
		b.disk.close()
		b.disk = nil
	}
}
func (b *LogBuf) closeFiles() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopFilesLocked()
}
func (b *LogBuf) fileProblem() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.disk != nil {
		return b.disk.problem
	}
	return ""
}

func (l LogLine) text() string {
	s := fmt.Sprintf("%s %s [%s] [%s] %s", l.Date, l.Time, l.Src, l.Level, l.Msg)
	if l.Hint != "" {
		s += "\r\n    " + l.Hint
	}
	return s + "\r\n"
}
