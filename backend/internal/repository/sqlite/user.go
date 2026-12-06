package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"eclat/internal/domain"
)

type UserRepo struct{ db *DB }

func NewUserRepo(db *DB) *UserRepo { return &UserRepo{db: db} }

func (r *UserRepo) Create(ctx context.Context, u *domain.User) error {
	res, err := r.db.q(ctx).ExecContext(ctx,
		`INSERT INTO users (email, password_hash, role, created_at) VALUES (?, ?, ?, ?)`,
		u.Email, u.PasswordHash, string(u.Role), u.CreatedAt.Unix())
	if isUniqueViolation(err) {
		return domain.ErrEmailTaken
	}
	if err != nil {
		return err
	}
	u.ID, err = res.LastInsertId()
	return err
}

func (r *UserRepo) UpgradeGuest(ctx context.Context, id int64, email, passwordHash string) error {
	res, err := r.db.q(ctx).ExecContext(ctx,
		`UPDATE users SET email = ?, password_hash = ?, role = ? WHERE id = ? AND role = ?`,
		email, passwordHash, string(domain.RoleCustomer), id, string(domain.RoleGuest))
	if isUniqueViolation(err) {
		return domain.ErrEmailTaken
	}
	return mustAffect(res, err, domain.ErrNotFound)
}

func (r *UserRepo) MergeGuest(ctx context.Context, guestID, intoID int64) error {
	return r.db.WithinTx(ctx, func(ctx context.Context) error {
		// Корзина гостя свежее: по совпавшим товарам берём его количество.
		if _, err := r.db.q(ctx).ExecContext(ctx,
			`INSERT INTO cart_items (user_id, product_id, quantity)
			 SELECT ?, product_id, quantity FROM cart_items WHERE user_id = ?
			 ON CONFLICT (user_id, product_id) DO UPDATE SET quantity = excluded.quantity`,
			intoID, guestID); err != nil {
			return err
		}
		if _, err := r.db.q(ctx).ExecContext(ctx,
			`UPDATE orders SET user_id = ? WHERE user_id = ?`, intoID, guestID); err != nil {
			return err
		}
		// Сессии и корзина гостя удаляются каскадом.
		_, err := r.db.q(ctx).ExecContext(ctx,
			`DELETE FROM users WHERE id = ? AND role = ?`, guestID, string(domain.RoleGuest))
		return err
	})
}

func (r *UserRepo) DeleteStaleGuests(ctx context.Context) error {
	_, err := r.db.q(ctx).ExecContext(ctx,
		`DELETE FROM users
		 WHERE role = ?
		   AND id NOT IN (SELECT user_id FROM sessions)
		   AND id NOT IN (SELECT user_id FROM orders)`, string(domain.RoleGuest))
	return err
}

func (r *UserRepo) GetByID(ctx context.Context, id int64) (*domain.User, error) {
	return r.get(ctx, `id = ?`, id)
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	return r.get(ctx, `email = ?`, email)
}

func (r *UserRepo) get(ctx context.Context, where string, arg any) (*domain.User, error) {
	var (
		u       domain.User
		role    string
		created int64
	)
	err := r.db.q(ctx).QueryRowContext(ctx,
		`SELECT id, email, password_hash, role, created_at FROM users WHERE `+where, arg).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &role, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Role = domain.Role(role)
	u.CreatedAt = time.Unix(created, 0)
	return &u, nil
}

type SessionRepo struct{ db *DB }

func NewSessionRepo(db *DB) *SessionRepo { return &SessionRepo{db: db} }

func (r *SessionRepo) Create(ctx context.Context, s *domain.Session) error {
	_, err := r.db.q(ctx).ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		s.TokenHash, s.UserID, s.ExpiresAt.Unix(), s.CreatedAt.Unix())
	return err
}

func (r *SessionRepo) GetByTokenHash(ctx context.Context, hash string) (*domain.Session, error) {
	var (
		s                domain.Session
		expires, created int64
	)
	err := r.db.q(ctx).QueryRowContext(ctx,
		`SELECT token_hash, user_id, expires_at, created_at FROM sessions WHERE token_hash = ?`, hash).
		Scan(&s.TokenHash, &s.UserID, &expires, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.ExpiresAt = time.Unix(expires, 0)
	s.CreatedAt = time.Unix(created, 0)
	return &s, nil
}

func (r *SessionRepo) Delete(ctx context.Context, hash string) error {
	_, err := r.db.q(ctx).ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash)
	return err
}

func (r *SessionRepo) DeleteExpired(ctx context.Context, now time.Time) error {
	_, err := r.db.q(ctx).ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, now.Unix())
	return err
}
