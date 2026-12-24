// Package middleware предоставляет набор слоев промежуточного программного обеспечения (HTTP middleware)
// для обеспечения аутентификации пользователей, логирования HTTP-запросов и прозрачного Gzip-сжатия.
package middleware

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/Sayfargo/yax-url-shortener/internal/core/transport/ctxkeys"
	httprequest "github.com/Sayfargo/yax-url-shortener/internal/core/transport/http/request"
	httpreponse "github.com/Sayfargo/yax-url-shortener/internal/core/transport/http/response"
)

// Middleware определяет сигнатуру функции для обертывания стандартных HTTP-обработчиков [http.Handler].
type Middleware func(http.Handler) http.Handler

// Logger описывает интерфейс логера, необходимого для работы middleware логирования.
type Logger interface {
	// Info записывает информационное сообщение с произвольным набором атрибутов структурированного лога.
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// TokenManager определяет контракт для выпуска и проверки пользовательских токенов аутентификации.
type TokenManager interface {
	ParseToken(token string) (string, error)
	IssueToken() (userID string, token string, err error)
}

const (
	realIPHeader = "X-Real-IP"
)

// SubnetAuth проверяет, что IP-адрес из заголовка X-Real-IP входит в доверенную подсеть.
// Если trustedSubnet пуста, все запросы отклоняются со статусом 403 Forbidden.
func SubnetAuth(trustedSubnet string, l Logger) (Middleware, error) {
	forbidden := func(w http.ResponseWriter) {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
	}

	if trustedSubnet == "" {
		return func(h http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				l.Warn("access denied: trusted subnet is not configured")
				forbidden(w)
			})
		}, nil
	}
	prefix, err := netip.ParsePrefix(trustedSubnet)
	if err != nil {
		return nil, fmt.Errorf("parse trusted subnet %q: %w", trustedSubnet, err)
	}
	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			realIP := r.Header.Get(realIPHeader)
			addr, err := netip.ParseAddr(realIP)
			if err != nil || !prefix.Contains(addr) {
				l.Warn("access denied by subnet auth", slog.String("real_ip", realIP))
				forbidden(w)
				return
			}

			h.ServeHTTP(w, r)
		})
	}, nil
}

// Auth возвращает middleware для аутентификации пользователей на основе зашифрованной куки сессии ("uid").
//
// Алгоритм работы:
//  1. Проверяется наличие куки "uid". Если она есть, токен расшифровывается и валидируется
//     через [TokenManager.ParseToken]. При ошибке возвращается статус 401 Unauthorized.
//  2. Если кука отсутствует ([http.ErrNoCookie]), выпускается новый идентификатор и зашифрованный токен
//     с помощью [TokenManager.IssueToken]. Токен выставляется клиенту в куку "uid"
//     со сроком действия 730 часов (примерно 1 месяц), флагами HttpOnly и SameSite=Lax.
//     При ошибке выпуска возвращается статус 500 Internal Server Error.
//  3. При иной ошибке чтения куки возвращается статус 400 Bad Request.
//  4. Успешно полученный или сгенерированный строковый ID пользователя помещается в контекст запроса
//     по ключу [ctxkeys.UserIDKey].
func Auth(tokens TokenManager) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			var userIDStr string

			cookie, err := r.Cookie("uid")

			switch {
			case err == nil:
				userIDStr, err = tokens.ParseToken(cookie.Value)
				if err != nil {
					http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
					return
				}
			case errors.Is(err, http.ErrNoCookie):
				var encryptedVal string
				userIDStr, encryptedVal, err = tokens.IssueToken()
				if err != nil {
					http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
					return
				}

				http.SetCookie(w, &http.Cookie{
					Name:     "uid",
					Value:    encryptedVal,
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
					Expires:  time.Now().Add(time.Hour * 730),
				})

			default:
				http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
				return
			}

			ctx := context.WithValue(r.Context(), ctxkeys.UserIDKey, userIDStr)
			next.ServeHTTP(w, r.WithContext(ctx))

		})
	}
}

// Logging возвращает middleware для профилирования и логирования входящих HTTP-запросов.
//
// По окончании обработки запроса метод выводит структурированную запись со следующими метриками:
//   - URI: путь запроса
//   - Method: HTTP-метод
//   - status: HTTP-статус ответа
//   - latency: общее время выполнения запроса
//   - size: размер тела ответа в байтах
func Logging(log Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rw := httpreponse.New(w)
			start := time.Now()

			next.ServeHTTP(rw, r)

			log.Info(
				"HTTP Request done",
				slog.String("uri", r.RequestURI),
				slog.String("method", r.Method),
				slog.Int("status", rw.GetStatusCode()),
				slog.Duration("latency", time.Since(start)),
				slog.Int("size", rw.GetBodySize()),
			)

		})
	}
}

// GzipCompress возвращает middleware для сквозного двухстороннего сжатия данных (Gzip).
//
// Поддерживаемые сценарии:
//  1. Если в заголовке запроса 'Accept-Encoding' содержится "gzip", поток ответа оборачивается
//     в [httpreponse.NewGzipWriter] для сжатия исходящих данных перед отправкой клиенту.
//  2. Если в заголовке запроса 'Content-Encoding' содержится "gzip", входящее тело запроса оборачивается
//     в [httprequest.NewGzipReader] для автоматической декомпрессии входящих данных, поступающих от клиента.
func GzipCompress() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			originalWriter := w

			acceptsGzip := strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")

			if acceptsGzip {
				gzipWriter := httpreponse.NewGzipWriter(w)

				originalWriter = gzipWriter

				defer gzipWriter.Close()
			}

			sendsGzip := strings.Contains(r.Header.Get("Content-Encoding"), "gzip")

			if sendsGzip {
				gzipReader, err := httprequest.NewGzipReader(r.Body)
				if err != nil {
					http.Error(
						w,
						"invalid gzip body",
						http.StatusBadRequest,
					)
					return
				}

				r.Body = gzipReader
				defer gzipReader.Close()
			}

			next.ServeHTTP(originalWriter, r)
		})
	}
}
