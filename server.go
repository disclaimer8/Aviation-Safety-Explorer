package main

import (
	"database/sql"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

const maxPageSize = 500

// pageParams reads ?limit= and ?offset=. SQLite treats a negative LIMIT as "no
// limit", so anything below 1 falls back to the default.
func pageParams(c *gin.Context, defaultLimit int) (limit, offset int) {
	limit, err := strconv.Atoi(c.Query("limit"))
	if err != nil || limit < 1 {
		limit = defaultLimit
	}
	offset, err = strconv.Atoi(c.Query("offset"))
	if err != nil || offset < 0 {
		offset = 0
	}
	return min(limit, maxPageSize), offset
}

// newHTTPServer sets the timeouts that gin's own Run leaves out; without them an
// idle or slow connection is held open forever.
func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// newRouter returns a router whose client address is the real peer. By default
// gin believes X-Forwarded-For from anyone, so a client could choose the address
// written to the access log. Behind a proxy, list that proxy here.
func newRouter() *gin.Engine {
	router := gin.Default()
	if err := router.SetTrustedProxies(nil); err != nil {
		log.Fatalf("Failed to set trusted proxies: %v", err)
	}
	return router
}

// StartServer initializes the Gin router and starts listening for HTTP requests.
func StartServer(db *sql.DB, port string) {
	// Start background geocoder
	StartGeocoder(db)

	gin.SetMode(gin.ReleaseMode)
	router := newRouter()

	// Serve static files from the "static" directory
	router.Static("/static", "./static")

	// Route for the main dashboard
	router.GET("/", func(c *gin.Context) {
		c.File("./static/index.html")
	})

	// Route for the flights dashboard
	router.GET("/flights", func(c *gin.Context) {
		c.File("./static/flights.html")
	})

	// API endpoint to get accidents
	router.GET("/api/accidents", func(c *gin.Context) {
		limit, offset := pageParams(c, 100)

		accidents, err := GetAccidents(db, limit, offset)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.Header("Cache-Control", "public, max-age=60") // Cache for 1 minute
		c.JSON(http.StatusOK, gin.H{
			"data":   accidents,
			"limit":  limit,
			"offset": offset,
		})
	})

	router.GET("/api/stats/aircrafts", func(c *gin.Context) {
		stats, err := GetAircraftStats(db)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Header("Cache-Control", "public, max-age=300") // Cache for 5 mins
		c.JSON(http.StatusOK, stats)
	})

	router.GET("/api/stats/operators", func(c *gin.Context) {
		stats, err := GetOperatorStats(db)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Header("Cache-Control", "public, max-age=300")
		c.JSON(http.StatusOK, stats)
	})

	// API endpoint to get flights
	router.GET("/api/flights", func(c *gin.Context) {
		limit, offset := pageParams(c, 50)

		flights, err := GetFlights(db, limit, offset)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.Header("Cache-Control", "public, max-age=60")
		c.JSON(http.StatusOK, gin.H{
			"data":   flights,
			"limit":  limit,
			"offset": offset,
		})
	})

	// Lightweight map endpoint returning only geocoded locations
	router.GET("/api/map_data", func(c *gin.Context) {
		query := `
			SELECT id, aircraft_model, fatalities, lat, lon 
			FROM accidents 
			WHERE lat IS NOT NULL AND lat != 0.000001 AND lat != 0
		`
		rows, err := db.Query(query)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer rows.Close()

		type MapPoint struct {
			ID         int     `json:"id"`
			Model      string  `json:"model"`
			Fatalities string  `json:"fatalities"`
			Lat        float64 `json:"lat"`
			Lon        float64 `json:"lon"`
		}

		var points []MapPoint
		for rows.Next() {
			var p MapPoint
			if err := rows.Scan(&p.ID, &p.Model, &p.Fatalities, &p.Lat, &p.Lon); err == nil {
				points = append(points, p)
			}
		}

		c.Header("Cache-Control", "public, max-age=300")
		c.JSON(http.StatusOK, points)
	})

	log.Printf("Server starting on http://localhost%s\n", port)
	if err := newHTTPServer(port, router).ListenAndServe(); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
