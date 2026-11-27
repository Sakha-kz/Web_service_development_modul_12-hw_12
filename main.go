package main

import (
	"encoding/json"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

type Movie struct {
	ID     int
	Title  string
	Genre  string
	Year   int
	Rating float64
}
type Store struct {
	mu     sync.RWMutex
	items  []Movie
	nextID int
}

func NewStore() *Store {
	return &Store{items: []Movie{{1, "The Shawshank Redemption", "Drama", 1994, 9.3}, {2, "Interstellar", "Sci-Fi", 2014, 8.7}, {3, "The Grand Budapest Hotel", "Comedy", 2014, 8.1}, {4, "Dune: Part Two", "Sci-Fi", 2024, 8.5}, {5, "Inside Out 2", "Animation", 2024, 7.6}}, nextID: 6}
}
func (s *Store) List() []Movie {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Movie{}, s.items...)
}
func (s *Store) Find(id int) (Movie, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.items {
		if v.ID == id {
			return v, true
		}
	}
	return Movie{}, false
}
func (s *Store) Add(v Movie) Movie {
	s.mu.Lock()
	defer s.mu.Unlock()
	v.ID = s.nextID
	s.nextID++
	s.items = append(s.items, v)
	return v
}
func (s *Store) Delete(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, v := range s.items {
		if v.ID == id {
			s.items = append(s.items[:i], s.items[i+1:]...)
			return true
		}
	}
	return false
}

type App struct{ store *Store }

func NewApp() *App { return &App{NewStore()} }
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.homeHandler)
	mux.HandleFunc("GET /movies", a.listHandler)
	mux.HandleFunc("GET /movies/{id}", a.getHandler)
	mux.HandleFunc("GET /movies/genre/{genre}", a.filterHandler)
	mux.HandleFunc("POST /movies", a.createHandler)
	mux.HandleFunc("DELETE /movies/{id}", a.deleteHandler)
	return mux
}
func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}
func (a *App) homeHandler(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]any{"service": "Movie Catalog API", "routes": []string{"GET /", "GET /movies", "GET /movies/{id}", "GET /movies/genre/{genre}", "GET /movies?minRating=VALUE", "POST /movies", "DELETE /movies/{id}"}})
}
func (a *App) listHandler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	minimum := 0.0
	if values, exists := q["minRating"]; exists {
		if len(values) != 1 {
			fail(w, 400, "Повторный параметр minRating")
			return
		}
		var err error
		minimum, err = strconv.ParseFloat(values[0], 64)
		if err != nil || math.IsNaN(minimum) || math.IsInf(minimum, 0) || minimum < 0 || minimum > 10 {
			fail(w, 400, "Некорректный параметр minRating")
			return
		}
	}
	year := 0
	if values, exists := q["year"]; exists {
		if len(values) != 1 {
			fail(w, 400, "Повторный year")
			return
		}
		var err error
		year, err = strconv.Atoi(values[0])
		if err != nil || year < 1 || year > 9999 {
			fail(w, 400, "Год должен быть от 1 до 9999")
			return
		}
	}
	result := []Movie{}
	for _, v := range a.store.List() {
		if float64(v.Rating) >= minimum && (year == 0 || v.Year == year) {
			result = append(result, v)
		}
	}
	respond(w, 200, result)
}
func pathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		fail(w, 400, "ID должен быть положительным целым числом")
		return 0, false
	}
	return id, true
}
func (a *App) getHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	v, found := a.store.Find(id)
	if !found {
		fail(w, 404, "Запись не найдена")
		return
	}
	respond(w, 200, v)
}
func (a *App) filterHandler(w http.ResponseWriter, r *http.Request) {
	result := []Movie{}
	value := r.PathValue("genre")
	for _, v := range a.store.List() {
		if strings.EqualFold(v.Genre, value) {
			result = append(result, v)
		}
	}
	respond(w, 200, result)
}

func (a *App) createHandler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	var v *Movie
	if err := d.Decode(&v); err != nil || v == nil {
		fail(w, 400, "Ожидается корректный JSON-объект")
		return
	}
	if err := d.Decode(new(any)); err != io.EOF {
		fail(w, 400, "Ожидается один JSON-объект")
		return
	}
	v.Title = strings.TrimSpace(v.Title)
	v.Genre = strings.TrimSpace(v.Genre)
	if v.Title == "" || v.Genre == "" || v.Year < 1 || v.Year > 9999 || v.Rating < 0 || v.Rating > 10 {
		fail(w, 400, "Название и жанр обязательны, год 1–9999, рейтинг 0–10")
		return
	}
	created := a.store.Add(*v)
	w.Header().Set("Location", "/movies/"+strconv.Itoa(created.ID))
	respond(w, 201, created)
}
func (a *App) deleteHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if !a.store.Delete(id) {
		fail(w, 404, "Запись не найдена")
		return
	}
	w.WriteHeader(204)
}

func main() {
	log.Println("Movie Catalog API: http://localhost:8080")
	log.Fatal(http.ListenAndServe("127.0.0.1:8080", NewApp().Handler()))
}
