package server

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// Проверяем именно встроенную в Go сборку, включая сгенерированные Vite имена.
func TestStaticFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	c := setup(t)
	index := httptest.NewRecorder()
	c.handler.ServeHTTP(index, httptest.NewRequest("GET", "/", nil))
	if index.Code != 200 || !strings.Contains(index.Body.String(), "PulseUp") {
		t.Fatal("нет стартовой страницы")
	}
	paths := regexp.MustCompile(`(?:src|href)="(/assets/[^"]+)"`).FindAllStringSubmatch(index.Body.String(), -1)
	if len(paths) < 2 {
		t.Fatal("проверьте сборку Vite")
	}
	for _, match := range paths {
		w := httptest.NewRecorder()
		c.handler.ServeHTTP(w, httptest.NewRequest("GET", match[1], nil))
		if w.Code != 200 || w.Body.Len() == 0 {
			t.Errorf("не загрузился %s", match[1])
		}
	}
}
