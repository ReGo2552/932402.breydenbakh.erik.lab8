package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"

	"lab8-catalog/internal/db"
	"lab8-catalog/internal/model"
)

const (
	headerContentType = "Content-Type"
	mimeJSON          = "application/json; charset=utf-8"

	pathParamID     = "id"
	queryCategoryID = "category_id"
	queryMinPrice   = "min_price"
	queryMaxPrice   = "max_price"
	querySearch     = "search"
	queryPage       = "page"
	queryLimit      = "limit"

	maxRequestBodyBytes = 1 << 20 // 1 МиБ, защита от слишком больших тел запросов
)

type apiError struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

type Handler struct {
	store *db.Store
}

func New(store *db.Store) *Handler {
	return &Handler{store: store}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux, staticDir string) {
	mux.HandleFunc("GET /api/categories", h.listCategories)
	mux.HandleFunc("GET /api/products", h.listProducts)
	mux.HandleFunc("GET /api/products/{id}", h.getProduct)
	mux.HandleFunc("POST /api/products", h.createProduct)
	mux.HandleFunc("PUT /api/products/{id}", h.updateProduct)
	mux.HandleFunc("DELETE /api/products/{id}", h.deleteProduct)

	if staticDir != "" {
		mux.Handle("/", http.FileServer(http.Dir(staticDir)))
	}
}

func (h *Handler) listCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := h.store.ListCategories(r.Context())
	if err != nil {
		h.writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, categories)
}

func (h *Handler) listProducts(w http.ResponseWriter, r *http.Request) {
	filter, err := parseProductFilter(r)
	if err != nil {
		h.writeError(w, err)
		return
	}

	result, err := h.store.ListProducts(r.Context(), filter)
	if err != nil {
		h.writeInternalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) getProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		h.writeError(w, err)
		return
	}

	product, err := h.store.GetProduct(r.Context(), id)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, product)
}

func (h *Handler) createProduct(w http.ResponseWriter, r *http.Request) {
	in, err := decodeProductInput(r)
	if err != nil {
		h.writeError(w, err)
		return
	}

	validated, err := in.Validate()
	if err != nil {
		h.writeError(w, err)
		return
	}

	created, err := h.store.CreateProduct(r.Context(), validated)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) updateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		h.writeError(w, err)
		return
	}

	in, err := decodeProductInput(r)
	if err != nil {
		h.writeError(w, err)
		return
	}

	validated, err := in.Validate()
	if err != nil {
		h.writeError(w, err)
		return
	}

	updated, err := h.store.UpdateProduct(r.Context(), id, validated)
	if err != nil {
		h.writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) deleteProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		h.writeError(w, err)
		return
	}

	if err := h.store.DeleteProduct(r.Context(), id); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parsePathID(r *http.Request) (int64, error) {
	raw := r.PathValue(pathParamID)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, &model.ValidationError{Message: "некорректный идентификатор товара"}
	}
	return id, nil
}

func parseProductFilter(r *http.Request) (model.ProductFilter, error) {
	q := r.URL.Query()
	filter := model.ProductFilter{
		Search: strings.TrimSpace(q.Get(querySearch)),
		Page:   model.DefaultPage,
		Limit:  model.DefaultLimit,
	}

	if raw := strings.TrimSpace(q.Get(queryCategoryID)); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return filter, &model.ValidationError{Message: "некорректный параметр category_id"}
		}
		filter.CategoryID = &id
	}

	if raw := strings.TrimSpace(q.Get(queryMinPrice)); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		// ParseFloat принимает NaN и Inf без ошибки, поэтому проверяем их отдельно.
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return filter, &model.ValidationError{Message: "min_price должен быть неотрицательным числом"}
		}
		filter.MinPrice = &v
	}

	if raw := strings.TrimSpace(q.Get(queryMaxPrice)); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return filter, &model.ValidationError{Message: "max_price должен быть неотрицательным числом"}
		}
		filter.MaxPrice = &v
	}

	if filter.MinPrice != nil && filter.MaxPrice != nil && *filter.MinPrice > *filter.MaxPrice {
		return filter, &model.ValidationError{Message: "min_price не может быть больше max_price"}
	}

	if raw := strings.TrimSpace(q.Get(queryPage)); raw != "" {
		p, err := strconv.Atoi(raw)
		if err != nil || p < 1 {
			return filter, &model.ValidationError{Message: "page должен быть целым числом >= 1"}
		}
		filter.Page = p
	}

	if raw := strings.TrimSpace(q.Get(queryLimit)); raw != "" {
		l, err := strconv.Atoi(raw)
		if err != nil || l < 1 || l > model.MaxLimit {
			return filter, &model.ValidationError{Message: "limit должен быть в диапазоне от 1 до 100"}
		}
		filter.Limit = l
	}

	return filter, nil
}

func decodeProductInput(r *http.Request) (model.ProductInput, error) {
	defer r.Body.Close()
	limited := io.LimitReader(r.Body, maxRequestBodyBytes)

	var in model.ProductInput
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return model.ProductInput{}, &model.ValidationError{Message: "некорректный JSON в теле запроса"}
	}
	// Отклоняем лишние данные после первого JSON-объекта.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return model.ProductInput{}, &model.ValidationError{Message: "некорректный JSON в теле запроса"}
	}
	return in, nil
}

// Единая точка маппинга доменных ошибок в HTTP-статусы 400, 404 и 500.
func (h *Handler) writeError(w http.ResponseWriter, err error) {
	var valErr *model.ValidationError
	switch {
	case errors.As(err, &valErr):
		writeJSON(w, http.StatusBadRequest, apiError{Error: valErr.Message, Fields: valErr.Fields})
	case errors.Is(err, model.ErrCategoryNotFound):
		writeJSON(w, http.StatusBadRequest, apiError{
			Error:  "указанная категория не существует",
			Fields: map[string]string{"category_id": "категория не найдена"},
		})
	case errors.Is(err, model.ErrNotFound):
		writeJSON(w, http.StatusNotFound, apiError{Error: "товар не найден"})
	default:
		h.writeInternalError(w, err)
	}
}

func (h *Handler) writeInternalError(w http.ResponseWriter, err error) {
	log.Printf("internal server error: %v", err)
	writeJSON(w, http.StatusInternalServerError, apiError{Error: "внутренняя ошибка сервера"})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set(headerContentType, mimeJSON)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
