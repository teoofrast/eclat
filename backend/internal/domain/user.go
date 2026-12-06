package domain

import "time"

type Role string

const (
	RoleCustomer Role = "customer"
	RoleAdmin    Role = "admin"
	// RoleGuest — покупатель без регистрации: аккаунт без email и пароля,
	// привязанный к браузеру сессией. Нужен, чтобы у гостя были корзина и заказы.
	RoleGuest Role = "guest"
)

// GuestEmailPrefix — начало служебного значения в поле email у гостя.
// Такое значение не проходит проверку email, поэтому не пересечётся с настоящим.
const GuestEmailPrefix = "guest:"

type User struct {
	ID           int64
	Email        string
	PasswordHash string
	Role         Role
	CreatedAt    time.Time
}

func (u *User) IsAdmin() bool { return u.Role == RoleAdmin }
func (u *User) IsGuest() bool { return u.Role == RoleGuest }

// Session хранится на сервере. В БД лежит только хэш токена,
// сам токен есть только в cookie у клиента.
type Session struct {
	TokenHash string
	UserID    int64
	ExpiresAt time.Time
	CreatedAt time.Time
}
