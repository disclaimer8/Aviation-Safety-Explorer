package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// SQLite reads a negative LIMIT as "no limit", so ?limit=-1 returned the whole table.
func TestPageParamsAreBounded(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		query         string
		limit, offset int
	}{
		{"", 100, 0},
		{"limit=20&offset=40", 20, 40},
		{"limit=-1&offset=-5", 100, 0},
		{"limit=0", 100, 0},
		{"limit=100000", maxPageSize, 0},
		{"limit=abc&offset=abc", 100, 0},
	}
	for _, tc := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/?"+tc.query, nil)
		limit, offset := pageParams(c, 100)
		if limit != tc.limit || offset != tc.offset {
			t.Errorf("%q: got %d, %d; want %d, %d", tc.query, limit, offset, tc.limit, tc.offset)
		}
	}
}

func TestServerHasTimeouts(t *testing.T) {
	srv := newHTTPServer(":0", http.NewServeMux())
	if srv.ReadHeaderTimeout == 0 || srv.ReadTimeout == 0 || srv.WriteTimeout == 0 || srv.IdleTimeout == 0 {
		t.Errorf("a timeout is missing: %+v", srv)
	}
}

// Every field comes from a scraped source, and Wikidata is publicly editable.
func TestPagesEscapeScrapedText(t *testing.T) {
	interpolation := regexp.MustCompile(`\$\{([^}]*)\}`)
	field := regexp.MustCompile(`\b(item|p|f|flight)\.\w+`)
	for _, page := range []string{"static/index.html", "static/flights.html"} {
		html, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range interpolation.FindAllStringSubmatch(string(html), -1) {
			if field.MatchString(m[1]) && !strings.HasPrefix(m[1], "esc(") && !strings.HasPrefix(m[1], "safeUrl(") {
				t.Errorf("%s: unescaped ${%s}", page, m[1])
			}
		}
	}
}

func TestForwardedHeaderIsNotTrusted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newRouter()
	var got string
	router.GET("/ip", func(c *gin.Context) { got = c.ClientIP() })
	req := httptest.NewRequest(http.MethodGet, "/ip", nil)
	req.RemoteAddr = "203.0.113.9:1234"
	req.Header.Set("X-Forwarded-For", "198.51.100.1")
	router.ServeHTTP(httptest.NewRecorder(), req)
	if got != "203.0.113.9" {
		t.Errorf("client address = %q, want the peer 203.0.113.9", got)
	}
}
