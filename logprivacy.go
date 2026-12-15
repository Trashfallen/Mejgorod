package main

import (
	"regexp"
	"strings"
)

// Очищаем до помещения в буфер, чтобы на экран, в буфер обмена, файл и ZIP
// попадал один и тот же текст. Адреса соединений оставляем для диагностики.
var (
	logURL        = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*(?:://|%3a%2f%2f)[^\s]+`)
	logBearer     = regexp.MustCompile(`(?i)\b(?:bearer|basic)\s+\S+`)
	logCredential = regexp.MustCompile(`(?i)(?:\b(?:authorization|proxy-authorization|(?:obfs[-_ ]?)?pass(?:word|wd)?|psk|pwd|uuid|(?:private|public|pre[-_ ]?shared|api|access)?[-_ ]?key|pbk|secret|(?:access[-_]?)?token|auth|subscription|cookie)\b|пароль|ключ|токен|подписка)\s*["']?\s*[:=]\s*`)
	logID         = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}\b|[A-Za-z0-9+/_-]{43,}={0,2}|\b[0-9a-fA-F]{24,}\b`)
	logPEM        = regexp.MustCompile(`(?s)-----BEGIN [^-]*KEY-----.*?(?:-----END [^-]*KEY-----|$)`)
)

func redactLog(s string) string {
	if strings.Contains(s, "-----BEGIN") {
		s = logPEM.ReplaceAllString(s, "[ключ скрыт]")
	}
	s = strings.ReplaceAll(s, `\/`, "/")
	s = strings.ReplaceAll(s, `\"`, `"`)
	if strings.Contains(s, "://") || strings.Contains(s, "%") {
		s = logURL.ReplaceAllString(s, "[ссылка скрыта]")
	}
	// Значение может содержать пробелы, кавычки и запятые. Отбрасываем остаток строки.
	parts := strings.Split(s, "\n")
	for i, line := range parts {
		if loc := logCredential.FindStringIndex(line); loc != nil {
			parts[i] = line[:loc[0]] + "[данные скрыты]"
		}
	}
	s = logBearer.ReplaceAllString(strings.Join(parts, "\n"), "[авторизация скрыта]")
	return logID.ReplaceAllString(s, "[ключ скрыт]")
}

func logHint(msg string) string {
	s := strings.ToLower(msg)
	switch {
	case strings.Contains(s, "certificate has expired"):
		return "Срок сертификата истек. Проверьте дату на компьютере и сертификат сервера"
	case strings.Contains(s, "x509:") || strings.Contains(s, "certificate verify"):
		return "Не удалось проверить сертификат. Проверьте имя сервера (SNI), дату и цепочку сертификатов"
	case strings.Contains(s, "address already in use") || strings.Contains(s, "only one usage"):
		return "Порт занят. Закройте второй экземпляр программы или смените порт"
	case strings.Contains(s, "permission denied") || strings.Contains(s, "access is denied"):
		return "Нет доступа. Проверьте права программы на папку данных и создание TUN"
	case strings.Contains(s, "no such host") || strings.Contains(s, "dns resolve") || strings.Contains(s, "dns lookup"):
		return "DNS не вернул адрес. Проверьте имя сервера и настройки DNS"
	case strings.Contains(s, "connection refused") || strings.Contains(s, "actively refused"):
		return "Сервер отклонил соединение. Проверьте порт и доступность службы"
	case strings.Contains(s, "authentication failed") || strings.Contains(s, "unauthorized") || strings.Contains(s, "invalid password"):
		return "Сервер не принял учетные данные. Проверьте пароль, ключ или актуальность подписки"
	case strings.Contains(s, "network is unreachable") || strings.Contains(s, "no route to host"):
		return "Нет маршрута до сервера. Проверьте сеть и таблицу маршрутов"
	case strings.Contains(s, "timeout") || strings.Contains(s, "deadline exceeded"):
		return "Ответ не пришел вовремя. Проверьте сеть и доступность сервера"
	case strings.Contains(s, "tls handshake"):
		return "Не удалось установить TLS-соединение. Проверьте SNI и параметры TLS"
	}
	return ""
}
