package handler_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"lab8-catalog/internal/db"
	"lab8-catalog/internal/handler"
	"lab8-catalog/internal/model"
)

// Поднимаем изолированный тестовый сервер с in-memory SQLite и стартовыми данными.
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	conn, err := db.Open(":memory:", true)
	if err != nil {
		t.Fatalf("open in-memory db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	mux := http.NewServeMux()
	handler.New(db.NewStore(conn)).RegisterRoutes(mux, "")
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func doJSON(t *testing.T, method, targetURL string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req, err := http.NewRequest(method, targetURL, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	return resp
}

// Проверяем граничные значения полей товара: допустимые нули и отказ на невалидных данных.
func TestCreateValidation(t *testing.T) {
	srv := newTestServer(t)

	tests := []struct {
		name       string
		payload    map[string]any
		wantStatus int
	}{
		{
			name: "нулевая цена и остаток допустимы",
			payload: map[string]any{
				"category_id": 1,
				"name":        "Бесплатный образец",
				"price":       0,
				"stock":       0,
			},
			wantStatus: http.StatusCreated,
		},
		{
			name: "отрицательная цена отклоняется",
			payload: map[string]any{
				"category_id": 1,
				"name":        "Товар с минусом",
				"price":       -0.01,
				"stock":       5,
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "отрицательный остаток отклоняется",
			payload: map[string]any{
				"category_id": 1,
				"name":        "Товар с отрицательным остатком",
				"price":       100,
				"stock":       -1,
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "пустое название из пробелов отклоняется",
			payload: map[string]any{
				"category_id": 1,
				"name":        "   ",
				"price":       100,
				"stock":       1,
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "несуществующая категория отклоняется",
			payload: map[string]any{
				"category_id": 9999,
				"name":        "Товар без категории",
				"price":       100,
				"stock":       1,
			},
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp := doJSON(t, http.MethodPost, srv.URL+"/api/products", tc.payload)
			defer resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("got status %d, want %d", resp.StatusCode, tc.wantStatus)
			}
		})
	}
}

// Проверяем границы query-параметров и поиск по кириллице без учёта регистра.
func TestFilterAndPagination(t *testing.T) {
	srv := newTestServer(t)

	badQueries := []string{
		"/api/products?min_price=-1",
		"/api/products?min_price=5000&max_price=1000",
		"/api/products?page=0",
		"/api/products?limit=101",
	}

	for _, q := range badQueries {
		t.Run("некорректный запрос "+q, func(t *testing.T) {
			resp := doJSON(t, http.MethodGet, srv.URL+q, nil)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("query %s: got %d, want 400", q, resp.StatusCode)
			}
		})
	}

	t.Run("фильтр по категории, цене и кириллическому поиску", func(t *testing.T) {
		params := url.Values{
			"category_id": {"1"},
			"min_price":   {"2000"},
			"max_price":   {"9000"},
			"search":      {"КЛАВИАТУРА"},
		}
		resp := doJSON(t, http.MethodGet, srv.URL+"/api/products?"+params.Encode(), nil)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("got %d, want 200", resp.StatusCode)
		}
		var page model.PaginatedProducts
		if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if page.Total != 1 || len(page.Items) != 1 {
			t.Fatalf("expected 1 product, got total=%d len=%d", page.Total, len(page.Items))
		}
	})
}

// Проверяем полный жизненный цикл товара: создание, обновление, удаление и 404 после удаления.
func TestProductCRUD(t *testing.T) {
	srv := newTestServer(t)

	createResp := doJSON(t, http.MethodPost, srv.URL+"/api/products", map[string]any{
		"category_id": 1,
		"name":        "Тестовый <script>alert(1)</script>",
		"price":       1234.56,
		"stock":       3,
		"description": "Описание товара",
	})
	defer createResp.Body.Close()
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d, want 201", createResp.StatusCode)
	}
	var created model.Product
	if err := json.NewDecoder(createResp.Body).Decode(&created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if created.ID == 0 || created.CategoryName == "" {
		t.Fatalf("unexpected created product: %+v", created)
	}

	itemURL := fmt.Sprintf("%s/api/products/%d", srv.URL, created.ID)
	updateResp := doJSON(t, http.MethodPut, itemURL, map[string]any{
		"category_id": 2,
		"name":        "Обновлённый товар",
		"price":       0,
		"stock":       0,
		"description": "Новое описание",
	})
	defer updateResp.Body.Close()
	if updateResp.StatusCode != http.StatusOK {
		t.Fatalf("update: got %d, want 200", updateResp.StatusCode)
	}

	delResp := doJSON(t, http.MethodDelete, itemURL, nil)
	defer delResp.Body.Close()
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: got %d, want 204", delResp.StatusCode)
	}

	getResp := doJSON(t, http.MethodGet, itemURL, nil)
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusNotFound {
		t.Fatalf("get deleted: got %d, want 404", getResp.StatusCode)
	}
}
