package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Конец интервала свободен: после 18:00–19:00 можно сразу идти на 19:00.
func overlaps(first string, minutes int, second string, otherMinutes int) bool {
	return first < endOf(second, otherMinutes) && second < endOf(first, minutes)
}

func endOf(start string, minutes int) string {
	t, err := time.ParseInLocation(stamp, start, clubTime)
	if err != nil {
		return ""
	}
	return t.Add(time.Duration(minutes) * time.Minute).Format(stamp)
}

// Запросы для тренера и клиента разные, но правило пересечения одно.
func busyAt(ctx context.Context, tx *sql.Tx, query, person, start string, minutes int) (bool, error) {
	rows, err := tx.QueryContext(ctx, query, person)
	if err != nil {
		return false, fmt.Errorf("read timetable: %w", err)
	}
	defer closeRows(rows)
	for rows.Next() {
		var other string
		var duration int
		if err := rows.Scan(&other, &duration); err != nil {
			return false, fmt.Errorf("read time: %w", err)
		}
		if overlaps(start, minutes, other, duration) {
			return true, nil
		}
	}
	return false, rows.Err()
}

func bookClass(ctx context.Context, tx *sql.Tx, client User, id string) (string, error) {
	// Сначала блокируем клиента (два разных занятия), затем занятие
	// (два разных клиента на последнее место). Обе блокировки живут до Commit.
	if _, err := tx.ExecContext(ctx, "UPDATE users SET valid_until=valid_until WHERE id=$1", client.ID); err != nil {
		return "", fmt.Errorf("lock client: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE classes SET capacity=capacity WHERE id=$1", id); err != nil {
		return "", fmt.Errorf("lock class: %w", err)
	}
	const details = `
 SELECT starts, duration, status, capacity - (
     SELECT COUNT(*) FROM bookings WHERE class_id=classes.id AND status='booked'
 )
 FROM classes
 WHERE id=$1`

	var start, status string
	var free, minutes int

	err := tx.QueryRowContext(ctx, details, id).Scan(&start, &minutes, &status, &free)
	if errors.Is(err, sql.ErrNoRows) {
		return "Занятие не найдено", nil
	}
	if err != nil {
		return "", fmt.Errorf("load class: %w", err)
	}
	if status != "open" || start <= now().Format(stamp) {
		return "Запись закрыта", nil
	}
	if client.Until < start[:10] {
		return "На дату занятия нужен действующий абонемент", nil
	}
	const bookedTimes = `
 SELECT c.starts,c.duration
 FROM bookings b JOIN classes c ON c.id=b.class_id
 WHERE b.client_id=$1 AND b.status='booked' AND c.status='open'`
	busy, err := busyAt(ctx, tx, bookedTimes, client.ID, start, minutes)
	if err != nil {
		return "", err
	}
	if busy {
		return "На это время уже есть запись", nil
	}
	if free <= 0 {
		return "Свободных мест нет", nil
	}
	_, err = tx.ExecContext(ctx, `
 INSERT INTO bookings(id,client_id,class_id,created_at)
 VALUES($1,$2,$3,$4)`, rand.Text(), client.ID, id, now().Format(stamp))
	if err != nil {
		return "", fmt.Errorf("book: %w", err)
	}
	return "Вы записаны на занятие", nil
}

func addClass(ctx context.Context, tx *sql.Tx, title, trainer, start string, capacity, minutes int) (string, error) {
	found, err := execute(ctx, tx, "UPDATE trainers SET name=name WHERE id=$1", trainer)
	if err != nil {
		return "", err
	}
	if !found {
		return "", formError("Выберите тренера")
	}
	const coachTimes = "SELECT starts,duration FROM classes WHERE trainer_id=$1 AND status!='cancelled'"
	busy, err := busyAt(ctx, tx, coachTimes, trainer, start, minutes)
	if err != nil {
		return "", err
	}
	if busy {
		return "", formError("Тренер уже занят в это время")
	}
	_, err = tx.ExecContext(ctx, `
 INSERT INTO classes(id,title,starts,capacity,trainer_id,duration)
 VALUES($1,$2,$3,$4,$5,$6)`, rand.Text(), title, start, capacity, trainer, minutes)
	if err != nil {
		return "", fmt.Errorf("add class: %w", err)
	}
	return "Занятие добавлено", nil
}
