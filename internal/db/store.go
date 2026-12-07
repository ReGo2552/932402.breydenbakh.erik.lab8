package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"

	"lab8-catalog/internal/model"
)

const productSelectSQL = `
	SELECT p.id, p.category_id, c.name, p.name, p.price, p.stock, p.description
	FROM products p
	JOIN categories c ON c.id = p.category_id`

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

type Store struct {
	db *sql.DB
}

func NewStore(conn *sql.DB) *Store {
	return &Store{db: conn}
}

func (s *Store) ListCategories(ctx context.Context) ([]model.Category, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM categories ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	categories := make([]model.Category, 0)
	for rows.Next() {
		var c model.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, rows.Err()
}

func (s *Store) ListProducts(ctx context.Context, filter model.ProductFilter) (model.PaginatedProducts, error) {
	clauses := make([]string, 0, 4)
	args := make([]any, 0, 6)

	if filter.CategoryID != nil {
		clauses = append(clauses, "p.category_id = ?")
		args = append(args, *filter.CategoryID)
	}
	if filter.MinPrice != nil {
		clauses = append(clauses, "p.price >= ?")
		args = append(args, *filter.MinPrice)
	}
	if filter.MaxPrice != nil {
		clauses = append(clauses, "p.price <= ?")
		args = append(args, *filter.MaxPrice)
	}
	if filter.Search != "" {
		escaped := likeEscaper.Replace(strings.ToLower(filter.Search))
		clauses = append(clauses, utf8LowerSQLFunc+`(p.name) LIKE ? ESCAPE '\'`)
		args = append(args, "%"+escaped+"%")
	}

	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = " WHERE " + strings.Join(clauses, " AND ")
	}

	countQuery := "SELECT COUNT(*) FROM products p" + whereSQL
	var total int
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return model.PaginatedProducts{}, fmt.Errorf("count products: %w", err)
	}

	offset := (filter.Page - 1) * filter.Limit
	listQuery := productSelectSQL + whereSQL + ` ORDER BY p.id DESC LIMIT ? OFFSET ?`

	listArgs := append(append([]any{}, args...), filter.Limit, offset)
	rows, err := s.db.QueryContext(ctx, listQuery, listArgs...)
	if err != nil {
		return model.PaginatedProducts{}, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	items := make([]model.Product, 0)
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(
			&p.ID, &p.CategoryID, &p.CategoryName,
			&p.Name, &p.Price, &p.Stock, &p.Description,
		); err != nil {
			return model.PaginatedProducts{}, err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return model.PaginatedProducts{}, err
	}

	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(filter.Limit)))
	}

	return model.PaginatedProducts{
		Items:      items,
		Total:      total,
		Page:       filter.Page,
		Limit:      filter.Limit,
		TotalPages: totalPages,
	}, nil
}

func (s *Store) GetProduct(ctx context.Context, id int64) (model.Product, error) {
	query := productSelectSQL + ` WHERE p.id = ?`

	var p model.Product
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&p.ID, &p.CategoryID, &p.CategoryName,
		&p.Name, &p.Price, &p.Stock, &p.Description,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Product{}, model.ErrNotFound
	}
	if err != nil {
		return model.Product{}, err
	}
	return p, nil
}

func (s *Store) CreateProduct(ctx context.Context, in model.ValidatedProduct) (model.Product, error) {
	exists, err := s.categoryExists(ctx, in.CategoryID)
	if err != nil {
		return model.Product{}, err
	}
	if !exists {
		return model.Product{}, model.ErrCategoryNotFound
	}

	res, err := s.db.ExecContext(
		ctx,
		`INSERT INTO products (category_id, name, price, stock, description) VALUES (?, ?, ?, ?, ?)`,
		in.CategoryID, in.Name, in.Price, in.Stock, in.Description,
	)
	if err != nil {
		return model.Product{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return model.Product{}, err
	}
	return s.GetProduct(ctx, id)
}

func (s *Store) UpdateProduct(ctx context.Context, id int64, in model.ValidatedProduct) (model.Product, error) {
	exists, err := s.categoryExists(ctx, in.CategoryID)
	if err != nil {
		return model.Product{}, err
	}
	if !exists {
		return model.Product{}, model.ErrCategoryNotFound
	}

	res, err := s.db.ExecContext(
		ctx,
		`UPDATE products SET category_id = ?, name = ?, price = ?, stock = ?, description = ? WHERE id = ?`,
		in.CategoryID, in.Name, in.Price, in.Stock, in.Description, id,
	)
	if err != nil {
		return model.Product{}, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return model.Product{}, err
	}
	if affected == 0 {
		return model.Product{}, model.ErrNotFound
	}
	return s.GetProduct(ctx, id)
}

func (s *Store) DeleteProduct(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM products WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (s *Store) categoryExists(ctx context.Context, id int64) (bool, error) {
	var found int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM categories WHERE id = ?`, id).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
