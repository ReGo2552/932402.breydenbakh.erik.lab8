package model

import (
	"errors"
	"math"
	"strings"
)

const (
	DefaultPage  = 1
	DefaultLimit = 6
	MaxLimit     = 100

	MaxNameLength        = 200
	MaxDescriptionLength = 2000
)

var (
	ErrNotFound         = errors.New("resource not found")
	ErrCategoryNotFound = errors.New("category not found")
)

type ValidationError struct {
	Message string
	Fields  map[string]string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type Category struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Product struct {
	ID           int64   `json:"id"`
	CategoryID   int64   `json:"category_id"`
	CategoryName string  `json:"category_name"`
	Name         string  `json:"name"`
	Price        float64 `json:"price"`
	Stock        int     `json:"stock"`
	Description  string  `json:"description"`
}

// Указатели отличают отсутствующее поле в JSON от допустимого нуля (price = 0, stock = 0).
type ProductInput struct {
	CategoryID  *int64   `json:"category_id"`
	Name        *string  `json:"name"`
	Price       *float64 `json:"price"`
	Stock       *int     `json:"stock"`
	Description *string  `json:"description"`
}

type ValidatedProduct struct {
	CategoryID  int64
	Name        string
	Price       float64
	Stock       int
	Description string
}

func (in ProductInput) Validate() (ValidatedProduct, error) {
	fields := make(map[string]string)

	var out ValidatedProduct

	if in.CategoryID == nil || *in.CategoryID <= 0 {
		fields["category_id"] = "выберите корректную категорию"
	} else {
		out.CategoryID = *in.CategoryID
	}

	if in.Name == nil {
		fields["name"] = "название обязательно"
	} else {
		trimmed := strings.TrimSpace(*in.Name)
		if trimmed == "" {
			fields["name"] = "название не может быть пустым"
		} else if len([]rune(trimmed)) > MaxNameLength {
			fields["name"] = "название слишком длинное"
		} else {
			out.Name = trimmed
		}
	}

	if in.Price == nil {
		fields["price"] = "цена обязательна"
	} else if math.IsNaN(*in.Price) || math.IsInf(*in.Price, 0) {
		fields["price"] = "цена должна быть корректным числом"
	} else if *in.Price < 0 {
		fields["price"] = "цена не может быть отрицательной"
	} else {
		out.Price = math.Round(*in.Price*100) / 100
		if out.Price == 0 {
			out.Price = 0
		}
	}

	if in.Stock == nil {
		fields["stock"] = "остаток на складе обязателен"
	} else if *in.Stock < 0 {
		fields["stock"] = "остаток не может быть отрицательным"
	} else {
		out.Stock = *in.Stock
	}

	if in.Description != nil {
		trimmed := strings.TrimSpace(*in.Description)
		if len([]rune(trimmed)) > MaxDescriptionLength {
			fields["description"] = "описание слишком длинное"
		} else {
			out.Description = trimmed
		}
	}

	if len(fields) > 0 {
		return ValidatedProduct{}, &ValidationError{
			Message: "проверьте корректность заполнения полей",
			Fields:  fields,
		}
	}

	return out, nil
}

type ProductFilter struct {
	CategoryID *int64
	MinPrice   *float64
	MaxPrice   *float64
	Search     string
	Page       int
	Limit      int
}

type PaginatedProducts struct {
	Items      []Product `json:"items"`
	Total      int       `json:"total"`
	Page       int       `json:"page"`
	Limit      int       `json:"limit"`
	TotalPages int       `json:"total_pages"`
}
