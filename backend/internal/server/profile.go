package server

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

type Profile struct {
	Phone  string
	Height *int
	Weight *float64
}

func (a app) loadProfile(ctx context.Context, p *Page) error {
	const query = `
 SELECT COALESCE(p.phone,''),p.height_cm,p.weight_kg
 FROM users u LEFT JOIN profiles p ON u.id=p.client_id
 WHERE u.id=$1`
	var profile Profile
	err := a.db.QueryRowContext(ctx, query, p.Me.ID).Scan(&profile.Phone, &profile.Height, &profile.Weight)
	if err != nil {
		return fmt.Errorf("profile: %w", err)
	}
	p.Profile = &profile
	return nil
}

var phoneFormat = regexp.MustCompile(`^[+]?[0-9 ()-]{7,24}$`)
var loginFormat = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,31}$`)

func saveProfile(tx *sql.Tx, r *http.Request, u User) (string, error) {
	name := strings.TrimSpace(r.PostFormValue("name"))
	if utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > 80 {
		return "", formError("Укажите имя от 2 до 80 символов")
	}
	phone := strings.TrimSpace(r.PostFormValue("phone"))
	if phone != "" {
		digits := strings.NewReplacer("+", "", " ", "", "(", "", ")", "", "-", "").Replace(phone)
		if !phoneFormat.MatchString(phone) || len(digits) < 7 || len(digits) > 15 {
			return "", formError("Проверьте номер телефона")
		}
	}
	// Пустое поле сохраняется как NULL: клиент может убрать свой рост или вес.
	var height *int
	if value := r.PostFormValue("height"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 50 || n > 260 {
			return "", formError("Укажите рост от 50 до 260 см")
		}
		height = &n
	}
	var weight *float64
	if value := r.PostFormValue("weight"); value != "" {
		n, err := strconv.ParseFloat(strings.ReplaceAll(value, ",", "."), 64)
		if err != nil || math.IsNaN(n) || n < 15 || n > 500 {
			return "", formError("Укажите вес от 15 до 500 кг")
		}
		weight = &n
	}
	ctx := r.Context()
	if _, err := tx.ExecContext(ctx, "UPDATE users SET name=$1 WHERE id=$2", name, u.ID); err != nil {
		return "", fmt.Errorf("name: %w", err)
	}
	const save = `
 INSERT INTO profiles(client_id,phone,height_cm,weight_kg) VALUES($1,$2,$3,$4)
 ON CONFLICT(client_id) DO UPDATE SET
 phone=excluded.phone, height_cm=excluded.height_cm, weight_kg=excluded.weight_kg`
	if _, err := tx.ExecContext(ctx, save, u.ID, phone, height, weight); err != nil {
		return "", fmt.Errorf("save profile: %w", err)
	}
	return "Профиль сохранён", nil
}

func verifyPassword(ctx context.Context, tx *sql.Tx, id, password string) (bool, error) {
	var hash string
	if err := tx.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=$1", id).Scan(&hash); err != nil {
		return false, fmt.Errorf("read password: %w", err)
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil, nil
}

func renameLogin(tx *sql.Tx, r *http.Request, u User) (string, error) {
	ctx := r.Context()
	login := strings.ToLower(strings.TrimSpace(r.PostFormValue("login")))
	if !loginFormat.MatchString(login) {
		return "", formError("Логин: от 3 до 32 символов, латиница, цифры, точка, дефис или подчёркивание")
	}
	ok, err := verifyPassword(ctx, tx, u.ID, r.PostFormValue("current"))
	if err != nil {
		return "", err
	}
	if !ok {
		return "", formError("Неверный текущий пароль")
	}
	var taken bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE LOWER(login)=$1)", login).Scan(&taken); err != nil {
		return "", fmt.Errorf("check login: %w", err)
	}
	if taken {
		return "", formError("Этот логин уже занят")
	}
	if _, err := tx.ExecContext(ctx, "UPDATE users SET login=$1 WHERE id=$2", login, u.ID); err != nil {
		return "", fmt.Errorf("rename: %w", err)
	}
	return "Логин изменён", nil
}
