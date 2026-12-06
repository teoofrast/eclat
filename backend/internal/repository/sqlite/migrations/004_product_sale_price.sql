-- Цена со скидкой в тиынах. 0 — скидки нет, товар продаётся по price_minor.
ALTER TABLE products ADD COLUMN sale_price_minor INTEGER NOT NULL DEFAULT 0 CHECK (sale_price_minor >= 0);
