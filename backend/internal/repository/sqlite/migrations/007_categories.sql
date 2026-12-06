-- Категории каталога. Товар лежит не более чем в одной категории;
-- при удалении категории её товары остаются без категории.
CREATE TABLE categories (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE,
    created_at INTEGER NOT NULL
);

ALTER TABLE products ADD COLUMN category_id INTEGER REFERENCES categories (id) ON DELETE SET NULL;
CREATE INDEX products_category_id ON products (category_id);
