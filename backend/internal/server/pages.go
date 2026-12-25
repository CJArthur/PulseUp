package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

type Class struct {
	ID, Title, Trainer, Starts, Status string
	Duration, Capacity, Free           int
	Conflict, Mine, Past, Allowed      bool
}
type Trainer struct{ ID, Name, Speciality, Phone string }
type Participant struct{ ID, Name, Status string }
type Client struct {
	ID, Name, Login, Until, Operation string
	Pending                           bool
}
type Payment struct {
	Name, Date, End string
	Amount          int
}
type Page struct {
	Me                      User
	Tab, Today, Current     string
	Profile                 *Profile
	Pending, Active         bool
	Classes                 []Class
	Trainers                []Trainer
	Clients                 []Client
	Payments                []Payment
	Selected                *Class
	People                  []Participant
	Visits, Total, Requests int
}

var months = []string{"", "янв", "фев", "мар", "апр", "мая", "июн", "июл", "авг", "сен", "окт", "ноя", "дек"}

func dateLabel(value string) string {
	if value == "" {
		return "Нет абонемента"
	}
	layout := day
	if len(value) > 10 {
		layout = stamp
	}
	t, err := time.ParseInLocation(layout, value, clubTime)
	if err != nil {
		return "Дата неизвестна"
	}
	label := fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()], t.Year())
	if layout == stamp {
		label += t.Format(" · 15:04")
	}
	return label
}

func (a app) home(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p := Page{Tab: q.Get("tab"), Today: now().Format(day), Current: now().Format(stamp)}
	u, err := a.user(r)
	if errors.Is(err, http.ErrNoCookie) || errors.Is(err, sql.ErrNoRows) {
		respond(w, p)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	p.Me = u
	p.Active = u.Until >= p.Today
	if u.Temporary {
		respond(w, Page{Me: u})
		return
	}
	if u.Role == "client" {
		if err := a.loadProfile(r.Context(), &p); err != nil {
			fail(w, err)
			return
		}
	}
	if u.Role == "manager" {
		err = a.sales(r.Context(), &p)
	} else {
		err = a.schedule(r.Context(), &p, q.Get("class"))
	}
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, p)
}

func (a app) schedule(ctx context.Context, p *Page, selected string) error {
	trainers, err := a.db.QueryContext(ctx, "SELECT id,name,speciality,phone FROM trainers ORDER BY name")
	if err != nil {
		return fmt.Errorf("trainers: %w", err)
	}
	defer closeRows(trainers)
	for trainers.Next() {
		var t Trainer
		if err := trainers.Scan(&t.ID, &t.Name, &t.Speciality, &t.Phone); err != nil {
			return fmt.Errorf("trainer: %w", err)
		}
		p.Trainers = append(p.Trainers, t)
	}
	if err := trainers.Err(); err != nil {
		return fmt.Errorf("trainers: %w", err)
	}

	if p.Me.Role == "client" {
		err = a.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM renewals WHERE client_id=$1 AND status='pending')", p.Me.ID).Scan(&p.Pending)
		if err != nil {
			return fmt.Errorf("pending: %w", err)
		}
	}
	classes, err := a.listClasses(ctx, p.Me.ID)
	if err != nil {
		return err
	}
	for _, c := range classes {
		c.Past = c.Starts <= p.Current
		c.Allowed = p.Me.Until >= c.Starts[:10]
		if p.Me.Role == "client" {
			if c.Past || (p.Tab == "mine" && !c.Mine) {
				continue
			}
			for _, other := range classes {
				if other.Mine && c.ID != other.ID && overlaps(c.Starts, c.Duration, other.Starts, other.Duration) {
					c.Conflict = true
					break
				}
			}
		}
		p.Classes = append(p.Classes, c)
		if selected == c.ID {
			p.Selected = &c
		}
	}
	if p.Me.Role == "admin" && p.Selected != nil {
		return a.roster(ctx, p)
	}
	if p.Me.Role == "client" && p.Tab == "history" {
		p.Classes = nil
		history, err := a.db.QueryContext(ctx, `SELECT title,starts,b.status FROM bookings b JOIN classes c ON c.id=b.class_id
 WHERE b.client_id=$1 AND b.status IN ('visited','missed','cancelled') ORDER BY starts DESC`, p.Me.ID)
		if err != nil {
			return fmt.Errorf("history: %w", err)
		}
		defer closeRows(history)
		for history.Next() {
			var c Class
			if err := history.Scan(&c.Title, &c.Starts, &c.Status); err != nil {
				return fmt.Errorf("history: %w", err)
			}
			p.Classes = append(p.Classes, c)
		}
		return history.Err()
	}
	return nil
}

func (a app) roster(ctx context.Context, p *Page) error {
	rows, err := a.db.QueryContext(ctx, `SELECT b.id,u.name,b.status FROM bookings b JOIN users u ON u.id=b.client_id
 WHERE class_id=$1 AND b.status='booked' ORDER BY u.name`, p.Selected.ID)
	if err != nil {
		return fmt.Errorf("roster: %w", err)
	}
	defer closeRows(rows)
	for rows.Next() {
		var person Participant
		if err := rows.Scan(&person.ID, &person.Name, &person.Status); err != nil {
			return fmt.Errorf("participant: %w", err)
		}
		p.People = append(p.People, person)
	}
	return rows.Err()
}

func (a app) sales(ctx context.Context, p *Page) error {
	rows, err := a.db.QueryContext(ctx, `SELECT id,name,login,valid_until,
 EXISTS(SELECT 1 FROM renewals WHERE client_id=users.id AND status='pending') AS pending
 FROM users WHERE role='client' ORDER BY pending DESC,name`)
	if err != nil {
		return fmt.Errorf("clients: %w", err)
	}
	defer closeRows(rows)
	for rows.Next() {
		var c Client
		if err := rows.Scan(&c.ID, &c.Name, &c.Login, &c.Until, &c.Pending); err != nil {
			return fmt.Errorf("read client: %w", err)
		}
		if c.Pending {
			p.Requests++
		}
		c.Operation = rand.Text()
		if p.Tab != "requests" || c.Pending {
			p.Clients = append(p.Clients, c)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("clients: %w", err)
	}
	payments, err := a.db.QueryContext(ctx, `SELECT name,paid_at,ends,amount FROM payments JOIN users ON users.id=client_id ORDER BY paid_at DESC`)
	if err != nil {
		return fmt.Errorf("payments: %w", err)
	}
	defer closeRows(payments)
	for payments.Next() {
		var item Payment
		if err := payments.Scan(&item.Name, &item.Date, &item.End, &item.Amount); err != nil {
			return fmt.Errorf("payment: %w", err)
		}
		p.Total += item.Amount
		p.Payments = append(p.Payments, item)
	}
	if err := payments.Err(); err != nil {
		return fmt.Errorf("payments: %w", err)
	}
	return a.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM bookings WHERE status='visited'").Scan(&p.Visits)
}
func closeRows(rows *sql.Rows) {
	if err := rows.Close(); err != nil {
		slog.Error("close rows", "err", err)
	}
}

// В расписании показываем только действующие записи и считаем свободные места.
func (a app) listClasses(ctx context.Context, clientID string) ([]Class, error) {
	const query = `
 SELECT c.id, c.title, t.name, c.starts, c.duration, c.status, c.capacity,
        c.capacity - COUNT(b.id) AS free,
        COUNT(CASE WHEN b.client_id=$1 THEN 1 END)>0 AS mine
 FROM classes c
 JOIN trainers t ON t.id=c.trainer_id
 LEFT JOIN bookings b ON b.class_id=c.id AND b.status='booked'
 WHERE c.status='open'
 GROUP BY c.id, t.name
 ORDER BY c.starts, c.title`
	rows, err := a.db.QueryContext(ctx, query, clientID)
	if err != nil {
		return nil, fmt.Errorf("list classes: %w", err)
	}
	defer closeRows(rows)
	var list []Class
	for rows.Next() {
		var c Class
		if err := rows.Scan(&c.ID, &c.Title, &c.Trainer, &c.Starts, &c.Duration, &c.Status, &c.Capacity, &c.Free, &c.Mine); err != nil {
			return nil, fmt.Errorf("read class: %w", err)
		}
		list = append(list, c)
	}
	return list, rows.Err()
}
