-- Мягкое удаление: товар с deleted_at скрыт от покупателей, но остаётся
-- в админке и может быть восстановлен. NULL — товар не удалён.
ALTER TABLE products ADD COLUMN deleted_at INTEGER;
