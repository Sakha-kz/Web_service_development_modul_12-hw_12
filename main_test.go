package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func request(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestReadRoutes(t *testing.T) {
	h := NewApp().Handler()
	for _, tc := range []struct {
		method, path string
		status       int
		count        int
	}{
		{"GET", "/", 200, -1}, {"GET", "/unknown", 404, -1}, {"POST", "/", 405, -1},
		{"GET", "/movies", 200, 5}, {"GET", "/movies/2", 200, -1}, {"GET", "/movies/999", 404, -1}, {"GET", "/movies/abc", 400, -1}, {"GET", "/movies/0", 400, -1},
		{"GET", "/movies/genre/Comedy", 200, 1}, {"GET", "/movies/genre/missing", 200, 0},
		{"GET", "/movies?minRating=8.0", 200, 4}, {"GET", "/movies?minRating=bad", 400, -1}, {"GET", "/movies?minRating=", 400, -1}, {"GET", "/movies?minRating=-1", 400, -1}, {"GET", "/movies?minRating=NaN", 400, -1}, {"GET", "/movies?minRating=Inf", 400, -1}, {"GET", "/movies?minRating=1&minRating=2", 400, -1}, {"PUT", "/movies", 405, -1}, {"POST", "/movies/2", 405, -1}, {"GET", "/movies?year=2024", 200, 2}, {"GET", "/movies?year=2024&minRating=8", 200, 1}, {"GET", "/movies?year=abc", 400, -1}, {"GET", "/movies?year=", 400, -1}, {"GET", "/movies?year=0", 400, -1}, {"GET", "/movies?minRating=11", 400, -1},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := request(h, tc.method, tc.path, "")
			if w.Code != tc.status {
				t.Fatalf("got %d want %d: %s", w.Code, tc.status, w.Body.String())
			}
			if tc.count >= 0 {
				var items []Movie
				if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil {
					t.Fatal(err)
				}
				if items == nil || len(items) != tc.count {
					t.Fatalf("got %v want count %d", items, tc.count)
				}
			}
		})
	}
}
func TestSeedDetail(t *testing.T) {
	w := request(NewApp().Handler(), "GET", "/movies/2", "")
	var item Movie
	if err := json.Unmarshal(w.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	if item.Title != "Interstellar" || item.Rating != 8.7 {
		t.Fatal(item)
	}
}

func TestMutationFlow(t *testing.T) {
	h := NewApp().Handler()
	for _, body := range []string{"", "null", "[]", "{", "{} {}", "{\"Unknown\":1}", "{}", "{\"Title\":\"X\",\"Genre\":\"Y\",\"Year\":2024,\"Rating\":11}", "{\"Title\":\" \",\"Genre\":\"Y\",\"Year\":2024,\"Rating\":8}", "{\"Title\":\"X\",\"Genre\":\"Y\",\"Year\":0,\"Rating\":8}"} {
		if w := request(h, "POST", "/movies", body); w.Code != 400 {
			t.Fatalf("invalid %s: %d", body, w.Code)
		}
	}
	w := request(h, "POST", "/movies", `{"Title":"New Film","Genre":"Drama","Year":2025,"Rating":8.2}`)
	if w.Code != 201 || w.Header().Get("Location") != "/movies/6" {
		t.Fatal(w.Code, w.Body.String())
	}
	var created Movie
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	if created.ID != 6 {
		t.Fatal(created)
	}
	if w = request(h, "GET", "/movies/6", ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w = request(h, "DELETE", "/movies/6", ""); w.Code != 204 || w.Body.Len() != 0 {
		t.Fatal("delete", w.Code, w.Body.String())
	}
	if w = request(h, "GET", "/movies/6", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w = request(h, "DELETE", "/movies/6", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w = request(h, "DELETE", "/movies/abc", ""); w.Code != 400 {
		t.Fatal(w.Code)
	}
	w = request(h, "POST", "/movies", `{"Title":"New Film","Genre":"Drama","Year":2025,"Rating":8.2}`)
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	if created.ID != 7 {
		t.Fatal("ID reused")
	}
}
