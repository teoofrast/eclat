-- Ключ идемпотентности: повтор запроса на оформление с тем же ключом
-- возвращает уже созданный заказ, а не создаёт второй.
ALTER TABLE orders ADD COLUMN idempotency_key TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX orders_user_idempotency_key
    ON orders (user_id, idempotency_key)
    WHERE idempotency_key <> '';
