-- Цветной лейбл на карточке товара («Последний товар», «Новинка»…).
-- Пустой label — лейбла нет; label_color — имя цвета из палитры витрины.
ALTER TABLE products ADD COLUMN label TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN label_color TEXT NOT NULL DEFAULT '';
