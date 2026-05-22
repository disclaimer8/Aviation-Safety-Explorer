package main

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/playwright-community/playwright-go"
)

// FlightScraper handles the headless browser automation
type FlightScraper struct {
	ProxyURL string
}

func NewFlightScraper(proxy string) *FlightScraper {
	return &FlightScraper{ProxyURL: proxy}
}

// StartBackgroundWorker runs the scraper periodically for a list of routes
func (s *FlightScraper) StartBackgroundWorker(db *sql.DB, routes [][3]string) {
	log.Println("Starting background flight scraping worker...")
	for {
		for _, route := range routes {
			origin, dest, date := route[0], route[1], route[2]
			err := s.ScrapeRoute(db, origin, dest, date)
			if err != nil {
				log.Printf("Error scraping route %s-%s: %v", origin, dest, err)
			}
			// Sleep between requests to avoid bans
			time.Sleep(15 * time.Second)
		}
		log.Println("Finished a full scraping cycle. Sleeping for 1 hour...")
		time.Sleep(1 * time.Hour)
	}
}

// ScrapeRoute runs a playwright instance to fetch flights for a route
func (s *FlightScraper) ScrapeRoute(db *sql.DB, origin, dest, date string) error {
	log.Printf("Starting Playwright for route %s -> %s on %s", origin, dest, date)

	// Suppress installation error if already installed
	playwright.Install()

	pw, err := playwright.Run()
	if err != nil {
		return fmt.Errorf("could not start playwright: %w", err)
	}
	defer pw.Stop()

	// In production, Headless should be true. Sometimes false helps evade bots.
	options := playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
	}

	// Add proxy if provided by the user
	if s.ProxyURL != "" {
		options.Proxy = &playwright.Proxy{Server: s.ProxyURL}
	}

	browser, err := pw.Chromium.Launch(options)
	if err != nil {
		return fmt.Errorf("could not launch browser: %w", err)
	}
	defer browser.Close()

	// Use custom User-Agent to avoid generic headless agents
	context, err := browser.NewContext(playwright.BrowserNewContextOptions{
		UserAgent: playwright.String("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"),
	})
	if err != nil {
		return fmt.Errorf("could not create context: %w", err)
	}
	defer context.Close()

	page, err := context.NewPage()
	if err != nil {
		return fmt.Errorf("could not create page: %w", err)
	}

	// Google Flights URL format
	// Example: https://www.google.com/travel/flights?q=Flights%20to%20JFK%20from%20LHR%20on%202026-06-15%20oneway
	url := fmt.Sprintf("https://www.google.com/travel/flights?q=Flights%%20to%%20%s%%20from%%20%s%%20on%%20%s%%20oneway", dest, origin, date)
	log.Printf("Navigating to Google Flights: %s", url)

	if _, err = page.Goto(url, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(60000), // 60 seconds
	}); err != nil {
		return fmt.Errorf("could not goto: %w", err)
	}

	log.Println("Waiting for initial load and trying to accept cookies...")
	time.Sleep(3 * time.Second)

	// Try to accept cookies (required for Google Flights in Europe)
	buttons, _ := page.Locator("button").All()
	for _, btn := range buttons {
		text, _ := btn.InnerText()
		if text == "Accept all" || text == "I agree" || text == "Accept" {
			log.Println("Found cookie consent button, clicking...")
			btn.Click()
			time.Sleep(2 * time.Second)
			break
		}
	}

	log.Println("Waiting for flights to load...")
	// Wait for flight items to render (they typically use the .pIav2d class)
	// We'll also just sleep briefly to ensure dynamic prices are populated
	time.Sleep(5 * time.Second)

	log.Println("Extracting flight data...")
	elements, err := page.Locator(".pIav2d").All()
	if err != nil {
		return fmt.Errorf("failed to locate flight cards: %w", err)
	}

	if len(elements) == 0 {
		log.Println("No flights found or bot detection blocked the DOM rendering.")
		return nil
	}

	savedCount := 0
	for _, el := range elements {
		text, err := el.InnerText()
		if err != nil {
			continue
		}
		
		// Parse the text into structured fields
		dep, arr, air, dur, stops, prc := ParseRawFlight(text)
		
		flight := Flight{
			Origin:        origin,
			Destination:   dest,
			Date:          date,
			Price:         prc,
			Airline:       air,
			DepartureTime: dep,
			ArrivalTime:   arr,
			Duration:      dur,
			Stops:         stops,
			CrawledAt:     time.Now().Format(time.RFC3339),
		}

		if err := s.SaveFlight(db, flight); err != nil {
			log.Printf("Error saving flight: %v", err)
		} else {
			savedCount++
		}

		// Limit to top 5 flights per route
		if savedCount >= 5 {
			break
		}
	}

	log.Printf("Successfully extracted and saved %d flights for %s-%s", savedCount, origin, dest)
	return nil
}

func (s *FlightScraper) SaveFlight(db *sql.DB, f Flight) error {
	insertSQL := `INSERT INTO flights(origin, destination, date, price, airline, departure_time, arrival_time, duration, stops, crawled_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	statement, err := db.Prepare(insertSQL)
	if err != nil {
		return err
	}
	defer statement.Close()

	_, err = statement.Exec(f.Origin, f.Destination, f.Date, f.Price, f.Airline, f.DepartureTime, f.ArrivalTime, f.Duration, f.Stops, f.CrawledAt)
	if err != nil {
		return err
	}
	log.Printf("Saved flight: %s->%s %s (%s)", f.Origin, f.Destination, f.Airline, f.Price)
	return nil
}
