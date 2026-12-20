package xlog

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

func Test_RequestLogger_LevelFollowsStatus(t *testing.T) {
	var buf bytes.Buffer
	e := echo.New()
	e.Use(MiddlewareAttachDefaultsLogger(slog.New(slog.NewJSONHandler(&buf, nil))))
	e.Use(MiddlewareRequestLoggerSlog())
	returns := func(err error) echo.HandlerFunc { return func(echo.Context) error { return err } }
	e.GET("/ok", func(c echo.Context) error { return c.NoContent(http.StatusNoContent) })
	e.GET("/bad-request", returns(echo.NewHTTPError(http.StatusBadRequest, "name is required")))
	e.GET("/rate-limited", returns(echo.NewHTTPError(http.StatusTooManyRequests)))
	e.GET("/unavailable", returns(echo.NewHTTPError(http.StatusServiceUnavailable)))
	e.GET("/failed", returns(errors.New("query failed")))
	e.GET("/failed-after-responding", func(c echo.Context) error {
		return errors.Join(c.String(http.StatusOK, "partial"), errors.New("connection lost"))
	})

	for _, tc := range []struct {
		path   string
		status int
		level  string
		msg    string
	}{
		{"/ok", 204, "INFO", "REQUEST"},
		{"/bad-request", 400, "WARN", "REQUEST_ERROR"},
		{"/no-such-route", 404, "WARN", "REQUEST_ERROR"},
		{"/rate-limited", 429, "WARN", "REQUEST_ERROR"},
		{"/unavailable", 503, "ERROR", "REQUEST_ERROR"},
		{"/failed", 500, "ERROR", "REQUEST_ERROR"},
		{"/failed-after-responding", 200, "ERROR", "REQUEST_ERROR"},
	} {
		buf.Reset()
		res := httptest.NewRecorder()
		e.ServeHTTP(res, httptest.NewRequest(http.MethodGet, tc.path, nil))

		var line struct {
			Level  string
			Msg    string
			Status int
		}
		if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
			t.Fatalf("%s: want one log line, got %q: %v", tc.path, buf.String(), err)
		}
		if line.Level != tc.level || line.Msg != tc.msg || line.Status != tc.status || res.Code != tc.status {
			t.Errorf("%s: logged %+v and responded %d, want %s %s %d", tc.path, line, res.Code, tc.level, tc.msg, tc.status)
		}
	}
}
