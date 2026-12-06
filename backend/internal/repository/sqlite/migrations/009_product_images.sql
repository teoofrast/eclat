-- Несколько фото у товара. Главное фото — первое по position; его адрес
-- дублируется в products.image_url, чтобы каталог и корзина не ходили в эту таблицу.
CREATE TABLE product_images (
    id         INTEGER PRIMARY KEY,
    product_id INTEGER NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    url        TEXT    NOT NULL,
    position   INTEGER NOT NULL
);
CREATE INDEX product_images_product_id ON product_images (product_id, position);

INSERT INTO product_images (product_id, url, position)
SELECT id, image_url, 0 FROM products WHERE image_url <> '';
