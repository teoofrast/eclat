package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

const maxCategoryNameLen = 60

// Category — раздел каталога. Товар лежит не более чем в одной категории.
type Category struct {
	ID        int64
	Name      string
	CreatedAt time.Time
}

func (c *Category) Validate() error {
	c.Name = strings.TrimSpace(c.Name)
	switch {
	case c.Name == "":
		return Invalid("Укажите название категории")
	case utf8.RuneCountInString(c.Name) > maxCategoryNameLen:
		return Invalid("Слишком длинное название категории")
	}
	return nil
}
