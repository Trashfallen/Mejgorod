package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	webview "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

// Keep WebView2 failures outside the VPN process. Only the parent holds
// the pipe open. EOF closes the window on quit, crash or upgrade.
func (a *App) openWindow() {
	a.winMu.Lock()
	defer a.winMu.Unlock()
	if a.winInput != nil {
		if _, err := io.WriteString(a.winInput, "focus\n"); err == nil {
			return
		}
		a.winInput.Close()
		a.winInput = nil
	}
	cmd := exec.Command(a.paths.Exe, "--webview")
	pipe, err := cmd.StdinPipe()
	if err != nil {
		fatalBox("Не удалось создать канал окна")
		return
	}
	if err = cmd.Start(); err != nil {
		pipe.Close()
		fatalBox("Не удалось открыть окно Mejgorod")
		return
	}
	a.winInput = pipe
	fmt.Fprintln(pipe, a.port, a.token, a.settings.Get().Theme)
	go func() {
		err := cmd.Wait()
		a.winMu.Lock()
		if a.winInput == pipe {
			a.winInput = nil
		}
		a.winMu.Unlock()
		if err != nil {
			fatalBox("Не удалось запустить окно Mejgorod. Проверьте установку Microsoft Edge WebView2 Runtime и доступ к локальному профилю.")
		}
	}()
}

func webProfile() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(base) {
		return "", fmt.Errorf("invalid LocalAppData")
	}
	return filepath.Join(base, appName, "WebView2"), nil
}

func runWebView(input io.Reader) error {
	in := bufio.NewScanner(input)
	var port int
	var token, theme string
	if !in.Scan() {
		return io.ErrUnexpectedEOF
	}
	if n, err := fmt.Sscan(in.Text(), &port, &token, &theme); err != nil || n != 3 || port < 1 || port > 65535 || len(token) != 32 || strings.Trim(token, "0123456789abcdef") != "" {
		return fmt.Errorf("invalid UI endpoint")
	}
	if theme != "light" && theme != "dark" && theme != "auto" {
		return fmt.Errorf("invalid UI theme")
	}
	profile, err := webProfile()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(profile, 0700); err != nil {
		return err
	}
	// Do not inherit a browser profile or extension flags from the launcher.
	os.Unsetenv("WEBVIEW2_USER_DATA_FOLDER")
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--disable-extensions --disable-sync")
	view := webview.NewWithOptions(webview.WebViewOptions{
		DataPath: profile, AutoFocus: true,
		WindowOptions: webview.WindowOptions{Title: appName, Width: 1180, Height: 800, Center: true},
	})
	if view == nil {
		return fmt.Errorf("WebView2 unavailable")
	}
	hwnd := windows.HWND(uintptr(view.Window()))
	if err := view.Bind("mejSetCaption", func(dark bool, bg, text uint32) {
		setCaptionTheme(hwnd, dark, bg, text)
	}); err != nil {
		return err
	}
	releaseIcons := setWindowIcons(hwnd)
	defer releaseIcons()
	exe, _ := os.Executable()
	_ = tagWindow(hwnd, exe)
	view.Navigate(fmt.Sprintf("http://127.0.0.1:%d/#t=%s&theme=%s", port, token, theme))
	go func() {
		for in.Scan() {
			if in.Text() == "focus" {
				focusWindow(hwnd)
			}
		}
		closeWindow(hwnd)
	}()
	view.Run()
	return nil
}

func openURL(url string) {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	_ = cmd.Start()
	go cmd.Wait()
}

func openFolder(path string) {
	cmd := exec.Command("explorer.exe", path)
	_ = cmd.Start()
	go cmd.Wait()
}
