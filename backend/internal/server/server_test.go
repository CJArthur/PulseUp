package server

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// В тестах браузер заменяет Recorder: порты и внешний сервер не нужны.
type club struct {
	t       *testing.T
	db      *sql.DB
	handler http.Handler
}

func setup(t *testing.T) *club {
	t.Helper()
	db, err := Open(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	handler, err := New(db)
	if err != nil {
		t.Fatal(err)
	}
	return &club{t, db, handler}
}

func (c *club) request(cookie *http.Cookie, path string, data url.Values, status int) *httptest.ResponseRecorder {
	c.t.Helper()
	method := "GET"
	if data != nil {
		method = "POST"
	}
	r := httptest.NewRequest(method, "/api"+path, strings.NewReader(data.Encode()))
	if data != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, r)
	if w.Code != status {
		c.t.Fatalf("%s: код %d вместо %d, %s", path, w.Code, status, w.Body.String())
	}
	return w
}
func (c *club) login(login, pass string) *http.Cookie {
	c.t.Helper()
	w := c.request(nil, "/login", url.Values{"login": {login}, "password": {pass}}, 200)
	cookies := w.Result().Cookies()
	if len(cookies) == 0 {
		c.t.Fatalf("не удалось войти: %s", w.Header().Get("Location"))
	}
	return cookies[0]
}
func (c *club) value(query string, args ...any) string {
	c.t.Helper()
	var result string
	if err := c.db.QueryRowContext(c.t.Context(), query, args...).Scan(&result); err != nil {
		c.t.Fatal(err)
	}
	return result
}
func (c *club) check(cookie *http.Cookie, path, expected string) {
	c.t.Helper()
	w := c.request(cookie, "/state"+path[1:], nil, 200)
	if !strings.Contains(w.Body.String(), expected) {
		c.t.Errorf("%s: нет %q", path, expected)
	}
}

func TestClub(t *testing.T) {
	t.Chdir(t.TempDir())
	c := setup(t)
	c.check(nil, "/", "Today")
	client := c.login("client", "pulse123")
	manager := c.login("manager", "pulse123")
	admin := c.login("admin", "pulse123")
	guest := c.login("guest", "pulse123")
	c.check(client, "/?tab=trainers", "Пилатес")
	c.check(manager, "/", "Clients")
	c.check(admin, "/", "Classes")
	c.request(admin, "/manager/sell", url.Values{}, 403)
	c.request(manager, "/admin/create", url.Values{}, 403)
	c.request(client, "/admin/finish", url.Values{}, 403)
	c.request(nil, "/client/book", url.Values{}, 403)

	// Менеджер оформляет абонемент по заявке. Повторный клик безопасен.
	c.request(guest, "/client/renew", url.Values{}, 200)
	c.request(guest, "/client/renew", url.Values{}, 200)
	c.check(manager, "/?tab=requests", "guest")
	sale := url.Values{"id": {"guest"}, "operation": {"test-payment"}}
	c.request(manager, "/manager/sell", sale, 200)
	c.request(manager, "/manager/sell", sale, 200)
	if c.value("SELECT COUNT(*) FROM payments") != "1" || c.value("SELECT status FROM renewals") != "paid" {
		t.Fatal("ошибка учёта платежа")
	}
	c.check(manager, "/?tab=payments", "3500")

	starts := now().AddDate(0, 0, 4).Format(stamp)
	c.request(admin, "/admin/create", url.Values{"title": {"Бокс"}, "capacity": {"1"}, "trainer": {"2"}, "starts": {starts}}, 200)
	id := c.value("SELECT id FROM classes WHERE title='Бокс'")
	form := url.Values{"id": {id}}
	c.request(client, "/client/book", form, 200)
	c.request(client, "/client/book", form, 200)
	c.request(guest, "/client/book", form, 200)
	c.request(guest, "/client/cancel", form, 200)
	c.check(client, "/?tab=mine", "Бокс")
	c.check(admin, "/?class="+id, "Анна")
	if c.value("SELECT COUNT(*) FROM bookings WHERE status='booked'") != "1" {
		t.Fatal("ошибка вместимости")
	}
	c.request(client, "/client/cancel", form, 200)
	c.request(guest, "/client/book", form, 200)
	c.check(guest, "/?tab=mine", "Бокс")
	c.request(admin, "/admin/finish", form, 200)
	if c.value("SELECT status FROM classes WHERE id=$1", id) != "open" {
		t.Fatal("рано закрыли учёт")
	}
	if _, err := c.db.ExecContext(t.Context(), "UPDATE classes SET starts=$1 WHERE id=$2", now().AddDate(0, 0, -1).Format(stamp), id); err != nil {
		t.Fatal(err)
	}
	booking := c.value("SELECT id FROM bookings WHERE status='booked'")
	c.check(admin, "/?class="+id, "People")
	c.request(admin, "/admin/finish", url.Values{"id": {id}, "present": {booking}}, 200)
	c.request(admin, "/admin/finish", form, 200)
	c.check(guest, "/?tab=history", "visited")
	if c.value("SELECT status FROM bookings WHERE id=$1", booking) != "visited" {
		t.Fatal("ошибка учёта")
	}
}

func TestCredentials(t *testing.T) {
	t.Chdir(t.TempDir())
	c := setup(t)
	manager := c.login("manager", "pulse123")
	w := c.request(manager, "/manager/create", url.Values{"name": {"Тестовый клиент"}}, 200)
	match := regexp.MustCompile(`(club-[a-z0-9]+) / ([A-Za-z0-9]+)`).FindStringSubmatch(w.Body.String())
	if len(match) != 3 {
		t.Fatal("нет временного пароля")
	}
	client := c.login(match[1], match[2])
	c.check(client, "/", `"Temporary":true`)
	c.request(client, "/client/renew", url.Values{}, 403)
	c.request(client, "/password", url.Values{"password": {"new-password"}}, 200)
	client = c.login(match[1], "new-password")
	c.check(client, "/", "Тестовый клиент")
}

func TestLastPlace(t *testing.T) {
	t.Chdir(t.TempDir())
	c := setup(t)
	client := c.login("client", "pulse123")
	guest := c.login("guest", "pulse123")
	admin := c.login("admin", "pulse123")
	id := c.value("SELECT id FROM classes ORDER BY starts LIMIT 1")
	data := url.Values{"id": {id}}
	c.request(guest, "/client/book", data, 200)
	if c.value("SELECT COUNT(*) FROM bookings") != "0" {
		t.Fatal("запись без абонемента")
	}
	if _, err := c.db.ExecContext(t.Context(), "UPDATE users SET valid_until=$1 WHERE id='guest'", now().AddDate(0, 0, 10).Format(day)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.ExecContext(t.Context(), "UPDATE classes SET capacity=1 WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}

	// Два клиента отправляют запросы одновременно.
	start := make(chan struct{})
	result := make(chan int, 2)
	for _, cookie := range []*http.Cookie{client, guest} {
		go func() {
			r := httptest.NewRequest("POST", "/api/client/book", strings.NewReader(data.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.AddCookie(cookie)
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
		t.Fatal("место должно достаться одному клиенту")
	}
	c.request(admin, "/admin/cancel", data, 200)
	if c.value("SELECT status FROM bookings") != "cancelled" {
		t.Fatal("осталась запись после отмены занятия")
	}
}

func TestMissed(t *testing.T) {
	t.Chdir(t.TempDir())
	c := setup(t)
	client := c.login("client", "pulse123")
	admin := c.login("admin", "pulse123")
	id := c.value("SELECT id FROM classes ORDER BY starts LIMIT 1")
	form := url.Values{"id": {id}}
	c.request(client, "/client/book", form, 200)
	if _, err := c.db.ExecContext(t.Context(), "UPDATE classes SET starts=$1 WHERE id=$2", now().AddDate(0, 0, -1).Format(stamp), id); err != nil {
		t.Fatal(err)
	}
	if c.value("SELECT status FROM bookings") != "booked" {
		t.Fatal("пропуск до закрытия учёта")
	}
	c.request(admin, "/admin/finish", form, 200)
	if c.value("SELECT status FROM bookings") != "missed" {
		t.Fatal("ожидалась неявка")
	}
	c.check(client, "/?tab=history", "missed")
}
