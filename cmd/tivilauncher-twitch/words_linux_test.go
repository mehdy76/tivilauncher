package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
)

func TestWords(t *testing.T) {
	s := testServer(t)
	s.files = http.FileServerFS(fstest.MapFS{"player.html": {Data: []byte("<!doctype html><html><head><title>x</title></head></html>")}})
	web := httptest.NewServer(s)
	defer web.Close()
	s.host = strings.TrimPrefix(web.URL, "http://")
	s.join()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	page := httptest.NewRecorder()
	r := httptest.NewRequest("GET", web.URL+"/player.html?role=host", nil)
	s.ServeHTTP(page, r)
	if !strings.Contains(page.Body.String(), `<head><script src="/words.js"></script><title>`) ||
		!strings.Contains(page.Header().Get("Content-Security-Policy"), "ws://"+s.host) {
		t.Errorf("the page: %v %s", page.Header(), page.Body)
	}

	join := func(token, origin string) (*websocket.Conn, error) {
		conn, _, err := websocket.Dial(ctx, "ws://"+s.host+pathWords, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {origin}}}) //nolint:bodyclose // the library closes it
		if err == nil {
			err = conn.Write(ctx, websocket.MessageText, []byte(token))
		}
		return conn, err
	}
	if _, err := join(s.token, "https://player.twitch.tv"); err == nil {
		t.Error("a site has joined")
	}
	stranger, err := join("wrong", web.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := stranger.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Errorf("without the token: %v", err)
	}
	host, err := join(s.token, web.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.CloseNow() }()
	stream, err := join(s.token, web.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stream.CloseNow() }()
	for hub := s.words.(*words); ; time.Sleep(5 * time.Millisecond) {
		hub.mu.Lock()
		joined := len(hub.pages)
		hub.mu.Unlock()
		if joined == 2 {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("the pages have not joined")
		}
	}
	if err := host.Write(ctx, websocket.MessageText, []byte(`{"do":"pause"}`)); err != nil {
		t.Fatal(err)
	}
	if _, word, err := stream.Read(ctx); err != nil || string(word) != `{"do":"pause"}` {
		t.Errorf("%s, %v", word, err)
	}
	if err := stream.Write(ctx, websocket.MessageText, []byte("1")); err != nil {
		t.Fatal(err)
	}
	if _, word, err := host.Read(ctx); err != nil || string(word) != "1" { // and not its own
		t.Errorf("%s, %v", word, err)
	}
}
