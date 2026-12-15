package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"sync"
)

type Settings struct {
	Logs            LogOptions `json:"logs"`
	ConnectOnLaunch bool       `json:"connectOnLaunch"`
	TunStack        string     `json:"tunStack"`                // mixed | gvisor | system
	StrictRoute     bool       `json:"strictRoute"`             // tun.strict-route: защита от утечек DNS
	TunRoute        string     `json:"tunRoute"`                // auto | full | split (см. splitroute.go)
	NoUpdateCheck   bool       `json:"noUpdateCheck,omitempty"` // не проверять обновления при запуске
	ActiveProfile   string     `json:"activeProfile,omitempty"` // профиль (data/profiles/<имя>.yaml)
	ControllerPort  int        `json:"controllerPort"`          // порт API ядра и zashboard
	UIPort          int        `json:"uiPort"`                  // порт окна программы
	CorpAdapters    string     `json:"corpAdapters,omitempty"`  // части имени адаптера рабочего VPN, если он не узнаётся сам
	Theme           string     `json:"theme,omitempty"`         // auto (как в Windows) | light | dark
	Secret          string     `json:"secret"`                  // secret для API, если его нет в конфиге
}

func defaultSettings() Settings {
	return Settings{
		Logs:           LogOptions{Enabled: true, Days: 7, MaxMB: 20},
		TunStack:       "mixed",
		TunRoute:       "auto",
		Theme:          "auto",
		ControllerPort: 9090,
		UIPort:         17890,
		Secret:         randomHex(12),
	}
}

type SettingsStore struct {
	mu   sync.Mutex
	path string
	s    Settings
}

func loadSettings(path string) *SettingsStore {
	st := &SettingsStore{path: path, s: defaultSettings()}
	if b, err := os.ReadFile(path); err == nil {
		// поле не того типа: остальные поля читаются, это - по умолчанию; пишем в журнал
		if err := json.Unmarshal(b, &st.s); err != nil {
			log.Printf("настройки %s: %v", path, err)
		}
	}
	if !st.s.Logs.valid() {
		st.s.Logs.Days = 7
		st.s.Logs.MaxMB = 20
	}
	switch st.s.TunStack {
	case "mixed", "gvisor", "system":
	default:
		st.s.TunStack = "mixed"
	}
	switch st.s.TunRoute {
	case "auto", "full", "split":
	default:
		st.s.TunRoute = "auto"
	}
	switch st.s.Theme {
	case "auto", "light", "dark":
	default:
		st.s.Theme = "auto"
	}
	if st.s.ControllerPort <= 0 || st.s.ControllerPort > 65535 {
		st.s.ControllerPort = 9090
	}
	if st.s.UIPort <= 0 || st.s.UIPort > 65535 {
		st.s.UIPort = 17890
	}
	if st.s.Secret == "" {
		st.s.Secret = randomHex(12)
	}
	_ = st.saveLocked()
	return st
}

func (st *SettingsStore) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.s
}

// Update меняет копию и принимает ее только после записи на диск: не
// записалось - в памяти остаются прежние настройки, как и на диске.
func (st *SettingsStore) Update(fn func(*Settings)) (Settings, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	cand := st.s
	if b, err := json.Marshal(st.s); err == nil { // глубокая копия: срезы не общие с st.s
		cand = Settings{}
		_ = json.Unmarshal(b, &cand)
	}
	fn(&cand)
	if err := st.write(cand); err != nil {
		return st.s, err
	}
	st.s = cand
	return st.s, nil
}

func (st *SettingsStore) saveLocked() error { return st.write(st.s) }

func (st *SettingsStore) write(s Settings) error {
	b, _ := json.MarshalIndent(s, "", "  ")
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, st.path)
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
