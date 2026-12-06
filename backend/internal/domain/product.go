package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxProductNameLen        = 200
	maxProductDescriptionLen = 5000
	maxPriceMinor            = 1_000_000_000_00 // 1 млрд тенге
	maxStock                 = 1_000_000
	maxProductLabelLen       = 30
)

// Цвета лейбла — имена из палитры витрины, а не произвольный CSS:
// так лейблы остаются в стиле сайта, а в разметку не попадает чужой текст.
var labelColors = map[string]bool{"green": true, "gold": true, "red": true, "dark": true}

const defaultLabelColor = "green"

type Product struct {
	ID int64 // числовой id — только внутри сервера и базы
	// PublicID — случайный идентификатор для адресов и API вместо числового id.
	PublicID    string
	Name        string
	Description string
	PriceMinor  int64 // цена в тиынах (1 тенге = 100 тиынов)
	// SalePriceMinor — цена со скидкой в тиынах; 0 — скидки нет.
	SalePriceMinor int64
	Stock          int
	// Label — цветной лейбл на карточке («Последний товар»); пустой — лейбла нет.
	Label string
	// LabelColor — цвет лейбла из labelColors; пуст, когда лейбла нет.
	LabelColor string
	// CategoryID — категория товара; nil — без категории.
	CategoryID *int64
	// ImageURL — главное фото (первое из Images); пусто, если фото нет.
	ImageURL string
	// Images — все фото по порядку. Заполняется только при загрузке одного товара
	// (ProductRepository.GetByID); в списках и корзине хватает ImageURL.
	Images    []ProductImage
	Active    bool       // неактивные товары скрыты из каталога
	DeletedAt *time.Time // не nil — товар в корзине удалённых (мягкое удаление)
	CreatedAt time.Time
	UpdatedAt time.Time
}

// MaxProductImages — сколько фото может быть у одного товара.
const MaxProductImages = 10

type ProductImage struct {
	ID  int64
	URL string
}

// Visible сообщает, виден ли товар покупателям и можно ли его заказать.
func (p *Product) Visible() bool { return p.Active && p.DeletedAt == nil }

// FinalPriceMinor — цена, по которой товар продаётся сейчас (с учётом скидки).
func (p *Product) FinalPriceMinor() int64 {
	if p.SalePriceMinor > 0 {
		return p.SalePriceMinor
	}
	return p.PriceMinor
}

func (p *Product) Validate() error {
	p.Name = strings.TrimSpace(p.Name)
	p.Description = strings.TrimSpace(p.Description)
	p.Label = strings.TrimSpace(p.Label)
	switch {
	case p.Label == "":
		p.LabelColor = ""
	case p.LabelColor == "":
		p.LabelColor = defaultLabelColor
	}
	switch {
	case p.Name == "":
		return Invalid("Укажите название товара")
	case utf8.RuneCountInString(p.Name) > maxProductNameLen:
		return Invalid("Слишком длинное название")
	case utf8.RuneCountInString(p.Description) > maxProductDescriptionLen:
		return Invalid("Слишком длинное описание")
	case p.PriceMinor < 0 || p.PriceMinor > maxPriceMinor:
		return Invalid("Некорректная цена")
	case p.SalePriceMinor < 0 || (p.SalePriceMinor > 0 && p.SalePriceMinor >= p.PriceMinor):
		return Invalid("Цена со скидкой должна быть меньше обычной цены")
	case utf8.RuneCountInString(p.Label) > maxProductLabelLen:
		return Invalid("Слишком длинный лейбл")
	case p.Label != "" && !labelColors[p.LabelColor]:
		return Invalid("Неизвестный цвет лейбла")
	case p.Stock < 0 || p.Stock > maxStock:
		return Invalid("Некорректный остаток")
	}
	return nil
}
