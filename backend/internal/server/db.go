package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
	"log/slog"
	_ "modernc.org/sqlite"
	"os"
	"strings"

	"strconv"
	"time"
)

// Без DATABASE_URL можно запустить клуб прямо на ноутбуке.
func Open(ctx context.Context, url string) (*sql.DB, error) {
	return openDatabase(ctx, url, true)
}

// Migrate обновляет только схему, без создания учётных записей.
func Migrate(ctx context.Context, url string) error {
	db, err := openDatabase(ctx, url, false)
	if err != nil {
		return err
	}
	return db.Close()
}

func openDatabase(ctx context.Context, url string, seed bool) (*sql.DB, error) {
	if url == "" && os.Getenv("PULSEUP_MODE") == "server" {
		return nil, errors.New("для сервера необходим DATABASE_URL")
	}
	driver := "pgx"
	if url == "" {
		driver = "sqlite"
		url = "pulseup.db"
	}
	db, err := sql.Open(driver, url)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}
	if driver == "sqlite" {
		db.SetMaxOpenConns(1)
	}
	if err = prepare(ctx, db, driver, seed); err != nil {
		if closeErr := db.Close(); closeErr != nil {
			return nil, fmt.Errorf("prepare: %w, close: %w", err, closeErr)
		}
		return nil, fmt.Errorf("prepare: %w", err)
	}
	return db, nil
}

var clubTime = time.FixedZone("MSK", 3*3600)

func now() time.Time { return time.Now().In(clubTime) }

// При первом запуске создаём таблицы и учебные данные.
func prepare(ctx context.Context, db *sql.DB, driver string, seed bool) error {
	if driver == "sqlite" {
		if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys=ON"); err != nil {
			return fmt.Errorf("foreign keys: %w", err)
		}
	}
	if err := migrate(ctx, db, driver); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if !seed {
		return nil
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&count); err != nil {
		return fmt.Errorf("count: %w", err)
	}
	if count > 0 {
		return checkSeedPasswords(ctx, db)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	defer rollback(tx)
	for _, u := range []User{
		{Login: "admin", Name: "Алина Громова", Role: "admin"},
		{Login: "manager", Name: "Максим Орлов", Role: "manager"},
		{Login: "client", Name: "Анна Белова", Role: "client", Until: now().AddDate(0, 0, 20).Format(day)},
		{Login: "guest", Name: "Иван Лукин", Role: "client"},
	} {
		password := "pulse123"
		if os.Getenv("PULSEUP_MODE") == "server" {
			key := "INITIAL_" + strings.ToUpper(u.Login) + "_PASSWORD"
			password = os.Getenv(key)
			if len(password) < 16 || len(password) > 72 {
				return fmt.Errorf("нужен %s длиной от 16 до 72 байт", key)
			}
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("seed password: %w", err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO users(id,login,name,role,password_hash,valid_until) VALUES($1,$2,$3,$4,$5,$6)", u.Login, u.Login, u.Name, u.Role, string(hash), u.Until); err != nil {
			return fmt.Errorf("seed user: %w", err)
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO trainers VALUES
 ('1','Мария Волкова','Йога и растяжка','+7 000 000-01-01'),
 ('2','Денис Ким','Силовые тренировки','+7 000 000-01-02'),
 ('3','Софья Миронова','Пилатес','+7 000 000-01-03')`); err != nil {
		return fmt.Errorf("trainers: %w", err)
	}
	for i, title := range []string{"Йога", "Силовая", "Пилатес", "Стретчинг", "Функциональная", "Пилатес"} {
		start := now().AddDate(0, 0, i/3+1).Format(day) + []string{"T09:00", "T16:30", "T19:00"}[i%3]
		if _, err = tx.ExecContext(ctx, "INSERT INTO classes(id,title,trainer_id,starts,capacity) VALUES($1,$2,$3,$4,$5)", rand.Text(), title, strconv.Itoa(i%3+1), start, 12); err != nil {
			return fmt.Errorf("classes: %w", err)
		}
	}
	return tx.Commit()
}

func rollback(tx *sql.Tx) {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		slog.Error("rollback", "err", err)
	}
}

// Не публикуем базу, которую прежде запускали с общим учебным паролем.
func checkSeedPasswords(ctx context.Context, db *sql.DB) error {
	if os.Getenv("PULSEUP_MODE") != "server" {
		return nil
	}
	rows, err := db.QueryContext(ctx, "SELECT password_hash FROM users WHERE id IN ('client','guest','admin','manager')")
	if err != nil {
		return fmt.Errorf("seed logins: %w", err)
	}
	defer closeRows(rows)
	for rows.Next() {
		var hash string
		if err := rows.Scan(&hash); err != nil {
			return fmt.Errorf("seed hash: %w", err)
		}
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte("pulse123")) == nil {
			return errors.New("в базе есть учебный пароль: смените его до публикации")
		}
	}
	return rows.Err()
}
