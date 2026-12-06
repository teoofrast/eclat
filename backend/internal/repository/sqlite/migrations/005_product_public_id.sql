-- Публичный идентификатор товара для адресов и API: случайная строка, чтобы
-- наружу не уходил числовой id (по нему видно число товаров и легко перебирать).
-- Внутри базы связи по-прежнему идут по числовому id.
ALTER TABLE products ADD COLUMN public_id TEXT NOT NULL DEFAULT '';
UPDATE products SET public_id = lower(hex(randomblob(8)));
CREATE UNIQUE INDEX products_public_id ON products (public_id);
