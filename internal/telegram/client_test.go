package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const token = "123:SECRET"

func TestGetUpdates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bot"+token+"/getUpdates" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req["offset"].(float64) != 42 {
			t.Errorf("offset = %v", req["offset"])
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":[{"update_id":42,"message":{"message_id":1,"chat":{"id":7,"type":"private"},"text":"250 coffee"}}]}`)
	}))
	defer srv.Close()

	c := New(token, WithBaseURL(srv.URL))
	ups, err := c.GetUpdates(context.Background(), 42, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ups) != 1 || ups[0].Message.Chat.ID != 7 || ups[0].Message.Text != "250 coffee" {
		t.Fatalf("unexpected updates: %+v", ups)
	}
}

func TestAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":5}}`)
	}))
	defer srv.Close()

	_, err := New(token, WithBaseURL(srv.URL)).SendMessage(context.Background(), 1, "hi", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 429 || apiErr.RetryAfter != 5*time.Second {
		t.Fatalf("unexpected error: %#v", err)
	}
}

func TestErrorsNeverLeakToken(t *testing.T) {
	c := New(token, WithBaseURL("http://127.0.0.1:1")) // nothing listens here
	_, err := c.GetMe(context.Background())
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("token leaked into error: %v", err)
	}
}

func TestSendDocument(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, h, err := r.FormFile("document")
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(f)
		if h.Filename != "x.csv" || string(data) != "a,b\n" || r.FormValue("chat_id") != "9" {
			t.Errorf("unexpected upload %q %q chat=%s", h.Filename, data, r.FormValue("chat_id"))
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{}}`)
	}))
	defer srv.Close()

	if err := New(token, WithBaseURL(srv.URL)).SendDocument(context.Background(), 9, "x.csv", []byte("a,b\n"), ""); err != nil {
		t.Fatal(err)
	}
}
