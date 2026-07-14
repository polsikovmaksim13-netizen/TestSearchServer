package main

import (
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Структуры для тестового XML
type TestRow struct {
	ID        int    `xml:"id"`
	FirstName string `xml:"first_name"`
	LastName  string `xml:"last_name"`
	Age       int    `xml:"age"`
	About     string `xml:"about"`
	Gender    string `xml:"gender"`
}
type TestRoot struct {
	Rows []TestRow `xml:"row"`
}

// Тестовые данные (3 пользователя)
const xmlTestData = `<?xml version="1.0" encoding="UTF-8" ?>
<root>
  <row><id>0</id><first_name>Boyd</first_name><last_name>Wolf</last_name><age>22</age><about>Nulla cillum enim voluptate</about><gender>male</gender></row>
  <row><id>1</id><first_name>Hilda</first_name><last_name>Mayer</last_name><age>21</age><about>Sit commodo consectetur minim</about><gender>female</gender></row>
  <row><id>2</id><first_name>Brooks</first_name><last_name>Aguilar</last_name><age>25</age><about>Velit ullamco est aliqua</about><gender>male</gender></row>
</root>`

// SearchServer – хендлер для тестов (использует xmlTestData)
func SearchServer(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("AccessToken") != "valid_token" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	query := r.URL.Query().Get("query")
	orderField := r.URL.Query().Get("order_field")
	orderByStr := r.URL.Query().Get("order_by")
	limitStr := r.URL.Query().Get("limit")
	offsetStr := r.URL.Query().Get("offset")

	limit := 0
	if limitStr != "" {
		l, err := strconv.Atoi(limitStr)
		if err != nil || l < 0 {
			http.Error(w, `{"Error":"invalid limit"}`, http.StatusBadRequest)
			return
		}
		limit = l
	}
	offset := 0
	if offsetStr != "" {
		o, err := strconv.Atoi(offsetStr)
		if err != nil || o < 0 {
			http.Error(w, `{"Error":"invalid offset"}`, http.StatusBadRequest)
			return
		}
		offset = o
	}
	orderBy := 0
	if orderByStr != "" {
		o, err := strconv.Atoi(orderByStr)
		if err != nil || o < -1 || o > 1 {
			http.Error(w, `{"Error":"invalid order_by"}`, http.StatusBadRequest)
			return
		}
		orderBy = o
	}

	var root TestRoot
	if err := xml.Unmarshal([]byte(xmlTestData), &root); err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	var users []User
	for _, row := range root.Rows {
		fullName := row.FirstName + " " + row.LastName
		if query == "" {
			users = append(users, User{Id: row.ID, Name: fullName, Age: row.Age, About: row.About, Gender: row.Gender})
			continue
		}
		lowerQ := strings.ToLower(query)
		if strings.Contains(strings.ToLower(fullName), lowerQ) || strings.Contains(strings.ToLower(row.About), lowerQ) {
			users = append(users, User{Id: row.ID, Name: fullName, Age: row.Age, About: row.About, Gender: row.Gender})
		}
	}

	if orderField == "" {
		orderField = "Name"
	}
	switch orderField {
	case "Id":
		sort.Slice(users, func(i, j int) bool {
			if orderBy == OrderByDesc {
				return users[i].Id > users[j].Id
			}
			return users[i].Id < users[j].Id
		})
	case "Age":
		sort.Slice(users, func(i, j int) bool {
			if orderBy == OrderByDesc {
				return users[i].Age > users[j].Age
			}
			return users[i].Age < users[j].Age
		})
	case "Name":
		sort.Slice(users, func(i, j int) bool {
			if orderBy == OrderByDesc {
				return users[i].Name > users[j].Name
			}
			return users[i].Name < users[j].Name
		})
	default:
		http.Error(w, `{"Error":"ErrorBadOrderField"}`, http.StatusBadRequest)
		return
	}

	start := offset
	if start > len(users) {
		start = len(users)
	}
	end := start + limit
	if end > len(users) {
		end = len(users)
	}
	result := users[start:end]

	w.Header().Set("Content-Type", "application/json")
	if len(result) == 0 {
		w.Write([]byte("[]"))
		return
	}
	json.NewEncoder(w).Encode(result)
}

// ----------------------------------------------------------------------
// Тесты
// ----------------------------------------------------------------------

func TestSimpleSearch(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(SearchServer))
	defer ts.Close()

	client := &SearchClient{
		AccessToken: "valid_token",
		URL:         ts.URL,
	}
	req := SearchRequest{
		Limit:      10,
		Offset:     0,
		Query:      "Boyd",
		OrderField: "Name",
		OrderBy:    OrderByAsc,
	}
	resp, err := client.FindUsers(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Users) != 1 || resp.Users[0].Name != "Boyd Wolf" {
		t.Errorf("expected Boyd Wolf, got %+v", resp.Users)
	}
}

func TestFindUsersTable(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(SearchServer))
	defer ts.Close()

	tests := []struct {
		name          string
		req           SearchRequest
		token         string
		expectedCount int
		expectError   bool
		errContains   string
	}{
		{
			name: "search by name",
			req: SearchRequest{
				Limit: 10, Offset: 0, Query: "Boyd", OrderField: "Name", OrderBy: OrderByAsc,
			},
			token: "valid_token", expectedCount: 1, expectError: false,
		},
		{
			name: "search by about",
			req: SearchRequest{
				Limit: 10, Offset: 0, Query: "commodo", OrderField: "Name", OrderBy: OrderByAsc,
			},
			token: "valid_token", expectedCount: 1, expectError: false, // исправлено с 2 на 1
		},
		{
			name: "empty query returns all",
			req: SearchRequest{
				Limit: 10, Offset: 0, Query: "", OrderField: "Id", OrderBy: OrderByAsc,
			},
			token: "valid_token", expectedCount: 3, expectError: false,
		},
		{
			name: "invalid token",
			req: SearchRequest{
				Limit: 10, Offset: 0, Query: "", OrderField: "Name", OrderBy: OrderByAsc,
			},
			token: "bad", expectedCount: 0, expectError: true, errContains: "Bad AccessToken",
		},
		{
			name: "invalid order field",
			req: SearchRequest{
				Limit: 10, Offset: 0, Query: "", OrderField: "Invalid", OrderBy: OrderByAsc,
			},
			token: "valid_token", expectedCount: 0, expectError: true, errContains: "OrderFeld Invalid invalid",
		},
		{
			name: "negative limit",
			req: SearchRequest{
				Limit: -1, Offset: 0, Query: "", OrderField: "Name", OrderBy: OrderByAsc,
			},
			token: "valid_token", expectedCount: 0, expectError: true, errContains: "limit must be > 0",
		},
		{
			name: "negative offset",
			req: SearchRequest{
				Limit: 10, Offset: -1, Query: "", OrderField: "Name", OrderBy: OrderByAsc,
			},
			token: "valid_token", expectedCount: 0, expectError: true, errContains: "offset must be > 0",
		},
		{
			name: "limit > 25 capped",
			req: SearchRequest{
				Limit: 30, Offset: 0, Query: "", OrderField: "Name", OrderBy: OrderByAsc,
			},
			token: "valid_token", expectedCount: 3, expectError: false,
		},
		{
			name: "offset beyond data",
			req: SearchRequest{
				Limit: 10, Offset: 100, Query: "", OrderField: "Name", OrderBy: OrderByAsc,
			},
			token: "valid_token", expectedCount: 0, expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &SearchClient{AccessToken: tt.token, URL: ts.URL}
			resp, err := client.FindUsers(tt.req)

			if tt.expectError {
				if err == nil {
					t.Errorf("expected error but got none")
				}
				if tt.errContains != "" && !strings.Contains(err.Error(), tt.errContains) {
					t.Errorf("error %q does not contain %q", err.Error(), tt.errContains)
				}
				return
			}
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if len(resp.Users) != tt.expectedCount {
				t.Errorf("expected %d users, got %d", tt.expectedCount, len(resp.Users))
			}
		})
	}
}

func TestSorting(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(SearchServer))
	defer ts.Close()

	tests := []struct {
		name       string
		orderBy    int
		orderField string
		expected   []int
	}{
		{"asc by Id", OrderByAsc, "Id", []int{0, 1, 2}},
		{"desc by Id", OrderByDesc, "Id", []int{2, 1, 0}},
		{"asc by Age", OrderByAsc, "Age", []int{1, 0, 2}},
		{"desc by Age", OrderByDesc, "Age", []int{2, 0, 1}},
		{"asc by Name", OrderByAsc, "Name", []int{0, 2, 1}},   // исправлено
		{"desc by Name", OrderByDesc, "Name", []int{1, 2, 0}}, // исправлено
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &SearchClient{AccessToken: "valid_token", URL: ts.URL}
			req := SearchRequest{Limit: 10, Offset: 0, Query: "", OrderField: tt.orderField, OrderBy: tt.orderBy}
			resp, err := client.FindUsers(req)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(resp.Users) != len(tt.expected) {
				t.Fatalf("expected %d users, got %d", len(tt.expected), len(resp.Users))
			}
			for i, id := range tt.expected {
				if resp.Users[i].Id != id {
					t.Errorf("at pos %d expected ID %d, got %d", i, id, resp.Users[i].Id)
				}
			}
		})
	}
}

func TestNextPage(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(SearchServer))
	defer ts.Close()

	client := &SearchClient{AccessToken: "valid_token", URL: ts.URL}

	req := SearchRequest{Limit: 2, Offset: 0, Query: "", OrderField: "Id", OrderBy: OrderByAsc}
	resp, err := client.FindUsers(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Users) != 2 {
		t.Errorf("expected 2 users, got %d", len(resp.Users))
	}
	if !resp.NextPage {
		t.Errorf("expected NextPage=true, got false")
	}

	req.Limit = 3
	resp, err = client.FindUsers(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Users) != 3 {
		t.Errorf("expected 3 users, got %d", len(resp.Users))
	}
	if resp.NextPage {
		t.Errorf("expected NextPage=false, got true")
	}
}

func TestServerErrors(t *testing.T) {
	// 500
	ts500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Internal", http.StatusInternalServerError)
	}))
	defer ts500.Close()

	client := &SearchClient{AccessToken: "valid_token", URL: ts500.URL}
	_, err := client.FindUsers(SearchRequest{Limit: 10})
	if err == nil || err.Error() != "SearchServer fatal error" {
		t.Errorf("expected 'SearchServer fatal error', got %v", err)
	}

	// 400 с правильным JSON ошибки
	ts400 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"Error":"ErrorBadOrderField"}`, http.StatusBadRequest)
	}))
	defer ts400.Close()

	client.URL = ts400.URL
	_, err = client.FindUsers(SearchRequest{Limit: 10, OrderField: "Invalid"})
	if err == nil || !strings.Contains(err.Error(), "OrderFeld Invalid invalid") {
		t.Errorf("expected order field error, got %v", err)
	}

	// 400 с неизвестной ошибкой
	ts400Unknown := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"Error":"something"}`, http.StatusBadRequest)
	}))
	defer ts400Unknown.Close()

	client.URL = ts400Unknown.URL
	_, err = client.FindUsers(SearchRequest{Limit: 10})
	if err == nil || !strings.Contains(err.Error(), "unknown bad request error: something") {
		t.Errorf("expected unknown bad request, got %v", err)
	}

	// 400 с невалидным JSON
	ts400BadJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `not json`, http.StatusBadRequest)
	}))
	defer ts400BadJSON.Close()

	client.URL = ts400BadJSON.URL
	_, err = client.FindUsers(SearchRequest{Limit: 10})
	if err == nil || !strings.Contains(err.Error(), "cant unpack error json") {
		t.Errorf("expected json unpack error, got %v", err)
	}
}

func TestTimeout(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.Write([]byte("[]"))
	}))
	defer ts.Close()

	client := &SearchClient{AccessToken: "valid_token", URL: ts.URL}
	_, err := client.FindUsers(SearchRequest{Limit: 10})
	if err == nil || !strings.Contains(err.Error(), "timeout for") {
		t.Errorf("expected timeout error, got %v", err)
	}
}

func TestUnknownNetworkError(t *testing.T) {
	client := &SearchClient{AccessToken: "valid_token", URL: ""}
	_, err := client.FindUsers(SearchRequest{Limit: 10})
	if err == nil || !strings.Contains(err.Error(), "unknown error") {
		t.Errorf("expected unknown error, got %v", err)
	}
}
