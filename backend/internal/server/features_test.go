package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Два занятия у разных тренеров начинаются в одно время.
// Ещё одно пересекается частично, последнее начинается сразу после первого.
func TestScheduleConflicts(t *testing.T) {
	t.Chdir(t.TempDir())
	c := setup(t)
	admin := c.login("admin", "pulse123")
	client := c.login("client", "pulse123")
	date := now().AddDate(0, 0, 6).Format(day)
	create := func(title, clock, trainer, minutes string, status int) {
		t.Helper()
		c.request(admin, "/admin/create", url.Values{
			"title": {title}, "starts": {date + "T" + clock}, "trainer": {trainer},
			"duration": {minutes}, "capacity": {"8"},
		}, status)
	}
	create("Йога A", "19:00", "1", "75", 200)
	create("Бокс B", "19:00", "2", "60", 200)
	create("Пилатес C", "20:00", "3", "40", 200)
	create("Силовая D", "20:15", "1", "40", 200)
	create("Тренер занят", "20:14", "1", "60", 422)
	create("Неверная длительность", "21:00", "1", "0", 422)
	yoga := c.value("SELECT id FROM classes WHERE title='Йога A'")
	boxing := c.value("SELECT id FROM classes WHERE title='Бокс B'")
	pilates := c.value("SELECT id FROM classes WHERE title='Пилатес C'")
	power := c.value("SELECT id FROM classes WHERE title='Силовая D'")
	for _, id := range []string{yoga, boxing, pilates, power} {
		c.request(client, "/client/book", url.Values{"id": {id}}, 200)
	}
	if c.value("SELECT COUNT(*) FROM bookings WHERE status='booked'") != "2" {
		t.Fatal("неверная проверка пересечений")
	}
	c.check(client, "/", `"Conflict":true`)
	c.request(client, "/client/cancel", url.Values{"id": {yoga}}, 200)
	c.request(client, "/client/book", url.Values{"id": {boxing}}, 200)
	if c.value("SELECT COUNT(*) FROM bookings WHERE class_id=$1 AND status='booked'", boxing) != "1" {
		t.Fatal("после отмены время должно освободиться")
	}
}

func TestProfile(t *testing.T) {
	t.Chdir(t.TempDir())
	c := setup(t)
	user := c.login("client", "pulse123")
	manager := c.login("manager", "pulse123")
	admin := c.login("admin", "pulse123")
	data := url.Values{"id": {"guest"}, "name": {"Анна Тестовая"}, "phone": {"+7 999 123-45-67"}, "height": {"171"}, "weight": {"62.7"}}
	c.request(user, "/client/profile", data, 200)
	c.check(user, "/", "Анна Тестовая")
	c.check(user, "/", "62.7")
	for _, other := range []*http.Cookie{admin, manager, c.login("guest", "pulse123")} {
		body := c.request(other, "/state", nil, 200).Body.String()
		if strings.Contains(body, "62.7") || strings.Contains(body, "123-45-67") {
			t.Fatal("профиль доступен другому пользователю")
		}
	}
	c.request(manager, "/client/profile", data, 403)
	data.Set("weight", "-1")
	c.request(user, "/client/profile", data, 422)
	c.request(user, "/client/profile", url.Values{"name": {"Анна Тестовая"}}, 200)
	c.check(user, "/", `"Weight":null`)
	c.request(user, "/client/login", url.Values{"login": {"newlogin"}, "current": {"wrong"}}, 422)
	c.request(user, "/client/login", url.Values{"login": {"ADMIN"}, "current": {"pulse123"}}, 422)
	c.request(user, "/client/login", url.Values{"login": {"anna123"}, "current": {"pulse123"}}, 200)
	c.request(nil, "/login", url.Values{"login": {"client"}, "password": {"pulse123"}}, 401)
	otherSession := c.login("anna123", "pulse123")
	c.request(user, "/password", url.Values{"current": {"wrong"}, "password": {"changed-password"}}, 422)
	c.request(user, "/password", url.Values{"current": {"pulse123"}, "password": {"changed-password"}}, 200)
	c.request(otherSession, "/client/renew", url.Values{}, 403)
	c.request(nil, "/login", url.Values{"login": {"anna123"}, "password": {"pulse123"}}, 401)
	c.check(c.login("anna123", "changed-password"), "/", "Анна Тестовая")
}

func TestConcurrentBookings(t *testing.T) {
	t.Chdir(t.TempDir())
	c := setup(t)
	client := c.login("client", "pulse123")
	if _, err := c.db.ExecContext(t.Context(), "UPDATE classes SET starts=$1", now().AddDate(0, 0, 4).Format(stamp)); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	result := make(chan int, 2)
	for _, id := range []string{c.value("SELECT MIN(id) FROM classes"), c.value("SELECT MAX(id) FROM classes")} {
		go func() {
			r := httptest.NewRequest("POST", "/api/client/book", strings.NewReader(url.Values{"id": {id}}.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.AddCookie(client)
			w := httptest.NewRecorder()
			<-start
			c.handler.ServeHTTP(w, r)
			result <- w.Code
		}()
	}
	close(start)
	for range 2 {
		if code := <-result; code != 200 {
			t.Errorf("статус %d", code)
		}
	}
	if c.value("SELECT COUNT(*) FROM bookings") != "1" {
		t.Fatal("двойная запись")
	}
}

func TestOldDatabase(t *testing.T) {
	t.Chdir(t.TempDir())
	c := setup(t)
	if _, err := c.db.ExecContext(t.Context(), "DROP TABLE schema_migrations"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.ExecContext(t.Context(), "ALTER TABLE classes DROP COLUMN duration"); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), c.db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), c.db, "sqlite"); err != nil {
		t.Fatal(err)
	}
	if c.value("SELECT COUNT(*) FROM classes WHERE duration=60") != "6" {
		t.Fatal("после миграции ожидаются 6 часовых занятий")
	}
}
