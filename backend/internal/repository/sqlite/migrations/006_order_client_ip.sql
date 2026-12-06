-- Адрес, с которого оформлен заказ: по нему ограничивается число
-- неоплаченных заказов с одного адреса. У старых заказов пусто.
ALTER TABLE orders ADD COLUMN client_ip TEXT NOT NULL DEFAULT '';
CREATE INDEX orders_status_client_ip ON orders (status, client_ip);
