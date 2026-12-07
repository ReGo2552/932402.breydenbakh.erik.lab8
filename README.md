# Лабораторная работа №8: каталог товаров интернет-магазина (вариант 2)

Веб-приложение для управления каталогом товаров с категориями, фильтрацией, поиском и пагинацией. Серверная часть написана на Go (`net/http`) с базой SQLite (`modernc.org/sqlite`), клиентская на HTML5, CSS3 (Flex/Grid, mobile-first) и JS ES6+ (ES-модули, `fetch`, `<dialog>`).

## Запуск

Требуется Go 1.26+.

```bash
go run ./cmd/server
```

Сервер открывается на `http://localhost:8080`. При первом запуске создаётся база `catalog.db` со стартовыми категориями и товарами.

Необязательные переменные окружения:

| Переменная | По умолчанию | Назначение |
| --- | --- | --- |
| `PORT` | `8080` | Порт HTTP-сервера |
| `DB_PATH` | `catalog.db` | Путь к файлу SQLite |

## Тесты

```bash
go test -v ./...
```

В `internal/handler/handler_test.go` оставлены ключевые проверки:
- граничные значения при создании товара (`price = 0` и `stock = 0` принимаются; отрицательные цена и остаток, пустое название и несуществующая категория отклоняются с `400`);
- границы фильтрации и пагинации (`min_price = -1`, `min_price > max_price`, `page = 0`, `limit = 101`) и регистронезависимый поиск по кириллице;
- полный CRUD-цикл товара (`POST` -> `PUT` -> `DELETE` -> `GET` с `404`).

## Структура проекта

```text
cmd/server/main.go               точка входа, конфигурация и graceful shutdown
internal/model/model.go          модели, константы и валидация входных данных
internal/db/db.go                инициализация SQLite, схема, utf8_lower и стартовые данные
internal/db/store.go             SQL-запросы (JOIN, динамический WHERE, пагинация)
internal/handler/handler.go      HTTP-обработчики API и раздача статики
internal/handler/handler_test.go тесты граничных значений, фильтров и CRUD
web/                             клиентская часть (index.html, styles.css, js/api.js, render.js, main.js)
```

## Схема БД (ER-диаграмма)

```mermaid
erDiagram
    categories ||--o{ products : "содержит"

    categories {
        INTEGER id PK
        TEXT name UK "уникальное, не пустое"
    }

    products {
        INTEGER id PK
        INTEGER category_id FK "NOT NULL, ON DELETE RESTRICT"
        TEXT name "не пустое"
        REAL price "не меньше 0"
        INTEGER stock "целое, не меньше 0"
        TEXT description "по умолчанию пустая строка"
    }
```

Связь `products.category_id -> categories.id` работает с `PRAGMA foreign_keys = ON` и `ON DELETE RESTRICT`. На уровне таблицы `products` дополнительно заданы ограничения `CHECK (price >= 0)`, `CHECK (stock >= 0)` и `CHECK (length(trim(name)) > 0)`, а также индексы `idx_products_category_id` и `idx_products_price`.

## API-эндпоинты

| Метод | Путь | Назначение |
| --- | --- | --- |
| `GET` | `/api/categories` | Список всех категорий |
| `GET` | `/api/products` | Список товаров с фильтрами, поиском и пагинацией |
| `GET` | `/api/products/{id}` | Карточка одного товара |
| `POST` | `/api/products` | Создание товара (`201`) |
| `PUT` | `/api/products/{id}` | Обновление товара (`200`) |
| `DELETE` | `/api/products/{id}` | Удаление товара (`204`) |

### Параметры `GET /api/products`

| Параметр | Описание |
| --- | --- |
| `category_id` | Фильтр по идентификатору категории |
| `min_price`, `max_price` | Диапазон цен (неотрицательные числа, `min_price <= max_price`) |
| `search` | Регистронезависимый поиск по названию (включая кириллицу) |
| `page` | Номер страницы, целое число `>= 1` (по умолчанию `1`) |
| `limit` | Размер страницы от `1` до `100` (по умолчанию `6`) |

Пример ответа `GET /api/products?category_id=1&page=1&limit=6`:

```json
{
  "items": [
    {
      "id": 4,
      "category_id": 1,
      "category_name": "Электроника",
      "name": "Наушники Sony WH-1000XM5",
      "price": 29990,
      "stock": 0,
      "description": "Полноразмерные наушники с активным шумоподавлением."
    }
  ],
  "total": 4,
  "page": 1,
  "limit": 6,
  "total_pages": 1
}
```

### Пример создания товара

```bash
curl -X POST http://localhost:8080/api/products \
  -H "Content-Type: application/json" \
  -d '{"category_id":1,"name":"Монитор 27\"","price":24990,"stock":5,"description":"IPS, 144 Гц"}'
```

Ошибки возвращаются в формате `{"error": "...", "fields": {...}}` с кодами `400`, `404` или `500`.

## Реализация и защита

- Валидация выполняется на клиенте, на сервере и дублируется `CHECK`-ограничениями в SQLite.
- Все SQL-запросы параметризованы; спецсимволы `LIKE` экранируются через `ESCAPE '\'`, а для кириллицы зарегистрирована скалярная функция `utf8_lower`.
- На фронтенде не используется `innerHTML`: элементы создаются через `document.createElement` и заполняются через `textContent` для защиты от XSS.
- Имитация корзины сохраняет счётчик в `localStorage` (с откатом на хранение в памяти при блокировке хранилища) и отключает добавление товаров с `stock = 0`.
