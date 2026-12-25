package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const day = "2006-01-02"
const stamp = "2006-01-02T15:04"
const price = 3500

type formError string

func (e formError) Error() string { return string(e) }

type operation func(*sql.Tx, *http.Request, User) (string, error)

// Общая часть всех форм: проверка прав и одна транзакция на действие.
func (a app) action(role string, do operation) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := a.user(r)
		if err != nil || u.Role != role || u.Temporary {
			http.Error(w, "Доступ закрыт", 403)
			return
		}
		tx, err := a.db.BeginTx(r.Context(), nil)
		if err != nil {
			fail(w, err)
			return
		}
		defer rollback(tx)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Некорректная форма", 400)
			return
		}
		message, err := do(tx, r, u)
		var problem formError
		if errors.As(err, &problem) {
			http.Error(w, problem.Error(), 422)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		if err = tx.Commit(); err != nil {
			fail(w, err)
			return
		}
		if role == "manager" && r.PathValue("action") == "create" {
			respond(w, map[string]string{"Message": "Клиент создан", "Credentials": message})
			return
		}
		respond(w, map[string]string{"Message": message})
	}
}

// Клиент берётся из сессии, в форме достаточно ID занятия.
func clientAction(tx *sql.Tx, r *http.Request, u User) (string, error) {
	ctx := r.Context()
	id := r.FormValue("id")
	switch r.PathValue("action") {
	case "profile":
		return saveProfile(tx, r, u)
	case "login":
		return renameLogin(tx, r, u)
	case "renew":
		created, err := execute(ctx, tx,
			"INSERT INTO renewals(id,client_id,requested_at) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", rand.Text(), u.ID, now().Format(stamp))
		if err != nil {
			return "", err
		}
		if !created {
			return "Заявка уже отправлена", nil
		}
		return "Заявка отправлена менеджеру", nil
	case "cancel":
		cancelled, err := execute(ctx, tx, `UPDATE bookings SET status='cancelled'
 WHERE client_id=$1 AND class_id=$2 AND status='booked'
 AND class_id IN (SELECT id FROM classes WHERE starts>$3 AND status='open')`, u.ID, id, now().Format(stamp))
		if err != nil {
			return "", err
		}
		if !cancelled {
			return "Отмена недоступна", nil
		}
		return "Запись отменена", nil
	case "book":
		return bookClass(ctx, tx, u, id)
	}
	return "", formError("Неизвестная операция")
}

// Отделяем результат запроса от сообщения, которое увидит пользователь.
func execute(ctx context.Context, tx *sql.Tx, query string, args ...any) (bool, error) {
	result, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("save: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("affected: %w", err)
	}
	return n > 0, nil
}

func createClient(tx *sql.Tx, r *http.Request) (string, error) {
	ctx := r.Context()

	name := strings.TrimSpace(r.FormValue("name"))
	if len([]rune(name)) < 2 || len([]rune(name)) > 80 {
		return "", formError("Проверьте имя клиента")
	}
	id := rand.Text()
	login := "club-" + strings.ToLower(id[:8])
	password := rand.Text()[:12]
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("password: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO users(id,login,name,password_hash,role,temporary)
 VALUES($1,$2,$3,$4,'client',TRUE)`, id, login, name, string(hash)); err != nil {
		return "", fmt.Errorf("client: %w", err)
	}
	// Пароль нельзя помещать в адрес страницы. Показываем его один раз.
	return login + " / " + password, nil
}

func managerAction(tx *sql.Tx, r *http.Request, u User) (string, error) {
	ctx := r.Context()
	switch r.PathValue("action") {
	case "create":
		return createClient(tx, r)
	case "sell":
		client := r.FormValue("id")
		payment := r.FormValue("operation")
		if payment == "" {
			return "Обновите форму продажи", nil
		}
		// Два менеджера могут открыть одну карточку одновременно.
		if _, err := tx.ExecContext(ctx, "UPDATE users SET valid_until=valid_until WHERE id=$1 AND role='client'", client); err != nil {
			return "", fmt.Errorf("lock client: %w", err)
		}
		var until string
		err := tx.QueryRowContext(ctx, "SELECT valid_until FROM users WHERE id=$1 AND role='client'", client).Scan(&until)
		if errors.Is(err, sql.ErrNoRows) {
			return "Клиент не найден", nil
		}
		if err != nil {
			return "", fmt.Errorf("membership: %w", err)
		}
		today := now()
		start := today
		if until >= today.Format(day) {
			last, err := time.ParseInLocation(day, until, clubTime)
			if err != nil {
				return "", fmt.Errorf("period: %w", err)
			}
			start = last.AddDate(0, 0, 1)
		}
		end := start.AddDate(0, 0, 29).Format(day)
		paid, err := execute(ctx, tx,
			"INSERT INTO payments VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING", payment, client, u.ID, today.Format(stamp), start.Format(day), end, price)
		if err != nil {
			return "", err
		}
		if !paid {
			return "Эта оплата уже учтена", nil
		}
		if _, err = tx.ExecContext(ctx, "UPDATE users SET valid_until=$1 WHERE id=$2", end, client); err != nil {
			return "", fmt.Errorf("extend: %w", err)
		}
		if _, err = tx.ExecContext(ctx, "UPDATE renewals SET status='paid' WHERE client_id=$1 AND status='pending'", client); err != nil {
			return "", fmt.Errorf("request: %w", err)
		}
		return "Абонемент оформлен до " + dateLabel(end), nil
	}
	return "", formError("Неизвестная операция")
}

func adminAction(tx *sql.Tx, r *http.Request, u User) (string, error) {
	ctx := r.Context()
	id := r.FormValue("id")
	current := now()
	switch r.PathValue("action") {
	case "create":
		title := strings.TrimSpace(r.FormValue("title"))
		capacity, err := strconv.Atoi(r.FormValue("capacity"))
		if err != nil || capacity < 1 || capacity > 100 || title == "" || len([]rune(title)) > 60 {
			return "", formError("Проверьте название и число мест")
		}
		start, err := time.ParseInLocation(stamp, r.FormValue("starts"), clubTime)
		if err != nil || !start.After(current) {
			return "", formError("Выберите будущее время")
		}
		minutes := 60
		if raw := r.FormValue("duration"); raw != "" {
			minutes, err = strconv.Atoi(raw)
			if err != nil || minutes < 1 || minutes > 480 {
				return "", formError("Длительность от 1 до 480 минут")
			}
		}
		return addClass(ctx, tx, title, r.FormValue("trainer"), start.Format(stamp), capacity, minutes)
	case "cancel":
		changed, err := execute(ctx, tx, "UPDATE classes SET status='cancelled' WHERE id=$1 AND starts>$2 AND status='open'", id, current.Format(stamp))
		if err != nil {
			return "", err
		}
		if !changed {
			return "Отмена недоступна", nil
		}
		if _, err = tx.ExecContext(ctx, "UPDATE bookings SET status='cancelled' WHERE class_id=$1 AND status='booked'", id); err != nil {
			return "", fmt.Errorf("cancel: %w", err)
		}
		return "Занятие отменено", nil
	case "finish":
		// Только после закрытия списка можно отличить неявку от ещё не проверенной записи.
		changed, err := execute(ctx, tx, "UPDATE classes SET status='done' WHERE id=$1 AND starts<=$2 AND status='open'", id, current.Format(stamp))
		if err != nil {
			return "", err
		}
		if !changed {
			return "Учёт недоступен", nil
		}
		if _, err = tx.ExecContext(ctx, "UPDATE bookings SET status='missed' WHERE class_id=$1 AND status='booked'", id); err != nil {
			return "", fmt.Errorf("absent: %w", err)
		}
		for _, booking := range r.Form["present"] {
			if _, err = tx.ExecContext(ctx, "UPDATE bookings SET status='visited' WHERE id=$1 AND class_id=$2 AND status='missed'", booking, id); err != nil {
				return "", fmt.Errorf("visit: %w", err)
			}
		}
		return "Посещения сохранены", nil
	}
	return "", formError("Неизвестная операция")
}
