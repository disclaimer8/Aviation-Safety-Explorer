package main

import (
	"database/sql"
	"log"
	"regexp"
	"strings"
)

// ParseRawFlight extracts structured data from the raw text payload.
func ParseRawFlight(raw string) (departure, arrival, airline, duration, stops, price string) {
	lines := strings.Split(raw, "\n")
	var cleanLines []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" {
			cleanLines = append(cleanLines, t)
		}
	}

	if len(cleanLines) < 7 {
		// Not enough data to parse reliably, return raw string as airline
		return "N/A", "N/A", raw, "N/A", "N/A", "See raw data"
	}

	departure = cleanLines[0]
	// cleanLines[1] is usually "–"
	arrival = cleanLines[2]
	airline = cleanLines[3]
	duration = cleanLines[4]
	// cleanLines[5] is route like "LHR–JFK"
	stops = cleanLines[6]

	// Search backwards for price
	// Support spaces, commas, and dots as thousands separators
	priceRegex := regexp.MustCompile(`(€|\$|£|₹|¥)[\s\x{00a0}]?\d+([\s.,\x{00a0}]\d+)*|\d+([\s.,\x{00a0}]\d+)*[\s\x{00a0}]?(€|\$|£|₹|¥)`)
	for i := len(cleanLines) - 1; i >= 7; i-- {
		if priceRegex.MatchString(cleanLines[i]) {
			// Ensure it's not the CO2 emissions (+XX% emissions or kg CO2e)
			if !strings.Contains(strings.ToLower(cleanLines[i]), "kg") && !strings.Contains(strings.ToLower(cleanLines[i]), "emissions") {
				price = strings.ReplaceAll(cleanLines[i], "\u00A0", " ")
				break
			}
		}
	}
	
	if price == "" {
		price = "N/A"
	}

	return departure, arrival, airline, duration, stops, price
}

// MigrateFlights parses all existing raw flight entries and updates the database.
func MigrateFlights(db *sql.DB) {
	log.Println("Starting database migration for flights...")
	
	rows, err := db.Query(`SELECT id, airline FROM flights WHERE price = 'See raw data'`)
	if err != nil {
		log.Fatalf("Migration failed: %v", err)
	}
	defer rows.Close()

	type updateJob struct {
		id int
		raw string
	}
	var jobs []updateJob

	for rows.Next() {
		var j updateJob
		if err := rows.Scan(&j.id, &j.raw); err != nil {
			continue
		}
		jobs = append(jobs, j)
	}

	updateStmt, err := db.Prepare(`UPDATE flights SET departure_time=?, arrival_time=?, airline=?, duration=?, stops=?, price=? WHERE id=?`)
	if err != nil {
		log.Fatalf("Prepare statement failed: %v", err)
	}
	defer updateStmt.Close()

	count := 0
	for _, j := range jobs {
		dep, arr, air, dur, stops, prc := ParseRawFlight(j.raw)
		_, err := updateStmt.Exec(dep, arr, air, dur, stops, prc, j.id)
		if err == nil {
			count++
		}
	}

	log.Printf("Migration complete. Updated %d flights.", count)
}
