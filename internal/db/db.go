package db

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strings"
	"sync"

	"modernc.org/sqlite"
)

const (
	sqliteDriverName = "sqlite"
	utf8LowerSQLFunc = "utf8_lower"
)

var registerFuncsOnce sync.Once
var registerFuncsErr error

func registerSQLiteFunctions() error {
	registerFuncsOnce.Do(func() {
		registerFuncsErr = sqlite.RegisterDeterministicScalarFunction(
			utf8LowerSQLFunc,
			1,
			func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
				if len(args) == 0 || args[0] == nil {
					return nil, nil
				}
				switch v := args[0].(type) {
				case string:
					return strings.ToLower(v), nil
				case []byte:
					return strings.ToLower(string(v)), nil
				default:
					return strings.ToLower(fmt.Sprint(v)), nil
				}
			},
		)
	})
	return registerFuncsErr
}

const schemaSQL = `
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS categories (
    id   INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT    NOT NULL UNIQUE CHECK (length(trim(name)) > 0)
);

CREATE TABLE IF NOT EXISTS products (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    category_id INTEGER NOT NULL,
    name        TEXT    NOT NULL CHECK (length(trim(name)) > 0),
    price       REAL    NOT NULL CHECK (price >= 0),
    stock       INTEGER NOT NULL CHECK (stock >= 0),
    description TEXT    NOT NULL DEFAULT '',
    FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_products_category_id ON products(category_id);
CREATE INDEX IF NOT EXISTS idx_products_price       ON products(price);
`

type seedProduct struct {
	categoryName string
	name         string
	price        float64
	stock        int
	description  string
}

var defaultCategories = []string{
	"Электроника",
	"Одежда",
	"Книги",
	"Дом и кухня",
	"Спорт",
}

var defaultProducts = []seedProduct{
	{"Электроника", "Механическая клавиатура Keychron K2", 8990, 12, "Компактная беспроводная клавиатура с тактильными переключателями."},
	{"Электроника", "Беспроводная мышь Logitech MX Master 3S", 9490, 7, "Эргономичная мышь с тихими кликами и колесом MagSpeed."},
	{"Электроника", "USB-C хаб 7-в-1", 2490, 25, "HDMI 4K, 3x USB 3.0, SD/microSD и сквозная зарядка PD 100W."},
	{"Электроника", "Наушники Sony WH-1000XM5", 29990, 0, "Полноразмерные наушники с активным шумоподавлением."},
	{"Одежда", "Худи хлопковое оверсайз", 4200, 15, "Плотный футер 380 г/м², 100% хлопок, цвет графит."},
	{"Одежда", "Кроссовки беговые RunLite", 6800, 4, "Лёгкая сетчатая верхняя часть и амортизирующая подошва."},
	{"Книги", "Язык программирования Go", 1850, 9, "Алан Донован, Брайан Керниган: классическое руководство по Go."},
	{"Книги", "Чистая архитектура", 1490, 14, "Роберт Мартин: принципы проектирования поддерживаемых систем."},
	{"Книги", "Высоконагруженные приложения", 2600, 3, "Мартин Клеппман: устройство современных баз данных и распределённых систем."},
	{"Дом и кухня", "Френч-пресс стеклянный 600 мл", 1290, 18, "Термостойкое боросиликатное стекло и фильтр из нержавеющей стали."},
	{"Дом и кухня", "Настольная LED-лампа", 2190, 11, "Регулировка яркости и цветовой температуры, питание от USB-C."},
	{"Спорт", "Коврик для йоги TPE 6 мм", 1790, 20, "Нескользящая поверхность, ремень для переноски в комплекте."},
}

func Open(dsn string, seed bool) (*sql.DB, error) {
	if err := registerSQLiteFunctions(); err != nil {
		return nil, fmt.Errorf("register sqlite functions: %w", err)
	}

	conn, err := sql.Open(sqliteDriverName, dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)

	if _, err := conn.Exec(schemaSQL); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}

	if seed {
		if err := seedInitialData(conn); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("seed data: %w", err)
		}
	}

	return conn, nil
}

func seedInitialData(conn *sql.DB) error {
	var count int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM categories`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	catIDs := make(map[string]int64, len(defaultCategories))
	for _, name := range defaultCategories {
		res, err := tx.Exec(`INSERT INTO categories (name) VALUES (?)`, name)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		catIDs[name] = id
	}

	for _, p := range defaultProducts {
		_, err := tx.Exec(
			`INSERT INTO products (category_id, name, price, stock, description) VALUES (?, ?, ?, ?, ?)`,
			catIDs[p.categoryName], p.name, p.price, p.stock, p.description,
		)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}
