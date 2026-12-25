// Package server обрабатывает запросы Vue и раздаёт собранный интерфейс.
package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

//go:embed web/dist/*
var files embed.FS

type app struct {
	db *sql.DB
}

type User struct {
	ID, Login, Name, Role, Until string
	Temporary                    bool
}

func New(db *sql.DB) (http.Handler, error) {
	dist, err := fs.Sub(files, "web/dist")
	if err != nil {
		return nil, fmt.Errorf("open frontend: %w", err)
	}
	a := app{db: db}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /state", a.home)
	mux.HandleFunc("POST /login", a.login)
	mux.HandleFunc("POST /logout", a.logout)
	mux.HandleFunc("POST /password", a.password)
	mux.HandleFunc("POST /client/{action}", a.action("client", clientAction))
	mux.HandleFunc("POST /manager/{action}", a.action("manager", managerAction))
	mux.HandleFunc("POST /admin/{action}", a.action("admin", adminAction))
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			http.Error(w, "database unavailable", 503)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	root.Handle("/api/", http.StripPrefix("/api", mux))
	root.Handle("/", http.FileServerFS(dist))
	return http.NewCrossOriginProtection().Handler(root), nil
}

func fail(w http.ResponseWriter, err error) {
	slog.Error("запрос", "err", err)
	http.Error(w, "Не удалось выполнить операцию. Обновите страницу.", 500)
}

func respond(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Error("response", "err", err)
	}
}

func (a app) user(r *http.Request) (User, error) {
	cookie, err := r.Cookie("session")
	if err != nil {
		return User{}, err
	}
	var u User
	err = a.db.QueryRowContext(r.Context(), `SELECT u.id,login,name,role,valid_until,temporary FROM users u
 JOIN sessions s ON u.id=s.user_id WHERE s.token=$1 AND s.expires>$2`, cookie.Value, time.Now().Unix()).Scan(&u.ID, &u.Login, &u.Name, &u.Role, &u.Until, &u.Temporary)
	return u, err
}

func (a app) login(w http.ResponseWriter, r *http.Request) {
	var id, hash string
	err := a.db.QueryRowContext(r.Context(), "SELECT id,password_hash FROM users WHERE login=$1", strings.ToLower(strings.TrimSpace(r.FormValue("login")))).Scan(&id, &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		fail(w, err)
		return
	}
	password := r.FormValue("password")
	if err != nil || (os.Getenv("PULSEUP_MODE") == "server" && password == "pulse123") || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		http.Error(w, "Неверный логин или пароль", 401)
		return
	}
	token := rand.Text()
	if _, err = a.db.ExecContext(r.Context(), "INSERT INTO sessions VALUES($1,$2,$3)", token, id, time.Now().Add(12*time.Hour).Unix()); err != nil {
		fail(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "session", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil || os.Getenv("PULSEUP_HTTPS") == "true"})
	respond(w, map[string]string{"Message": ""})
}

func (a app) logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("session")
	if err == nil {
		if _, err = a.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE token=$1", cookie.Value); err != nil {
			fail(w, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: "session", Path: "/", MaxAge: -1})
	respond(w, map[string]string{"Message": ""})
}

func (a app) password(w http.ResponseWriter, r *http.Request) {
	u, err := a.user(r)
	if err != nil || (!u.Temporary && u.Role != "client") {
		http.Error(w, "Доступ закрыт", 403)
		return
	}
	pass := r.FormValue("password")
	if (os.Getenv("PULSEUP_MODE") == "server" && pass == "pulse123") || utf8.RuneCountInString(pass) < 8 || len(pass) > 72 {
		http.Error(w, "Минимум 8 символов, максимум 72 байта", 422)
		return
	}
	var oldHash string
	if err = a.db.QueryRowContext(r.Context(), "SELECT password_hash FROM users WHERE id=$1", u.ID).Scan(&oldHash); err != nil {
		fail(w, err)
		return
	}
	if !u.Temporary && bcrypt.CompareHashAndPassword([]byte(oldHash), []byte(r.FormValue("current"))) != nil {
		http.Error(w, "Неверный текущий пароль", 422)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(oldHash), []byte(pass)) == nil {
		http.Error(w, "Новый пароль совпадает с текущим", 422)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		fail(w, err)
		return
	}
	// Смена пароля и завершение всех сеансов должны произойти вместе.
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer rollback(tx)
	updated, err := execute(ctx, tx, "UPDATE users SET password_hash=$1,temporary=FALSE WHERE id=$2 AND password_hash=$3", string(hash), u.ID, oldHash)
	if err != nil {
		fail(w, err)
		return
	}
	if !updated {
		http.Error(w, "Войдите заново", 409)
		return
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=$1", u.ID); err != nil {
		fail(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "session", Path: "/", MaxAge: -1})
	respond(w, map[string]string{"Message": ""})
}
