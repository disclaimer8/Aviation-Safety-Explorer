package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"
)

func main() {
	startYear := flag.Int("start", 1980, "Year to start scraping from")
	endYear := flag.Int("end", time.Now().Year(), "Year to end scraping")
	dbPath := flag.String("db", "accidents.db", "Path to the SQLite database")
	serve := flag.Bool("serve", false, "Start the web server instead of scraping")
	wikidata := flag.Bool("wikidata", false, "Scrape global data from Wikidata")
	asn := flag.Bool("asn", true, "Scrape Aviation Safety Network")
	b3a := flag.Bool("b3a", false, "Scrape Bureau of Aircraft Accidents Archives")
	flights := flag.Bool("flights", false, "Start background flight scraper")
	proxy := flag.String("proxy", "", "Proxy URL for flight scraping (optional)")
	migrate := flag.Bool("migrate", false, "Run database migration to parse flight data")
	port := flag.String("port", ":8080", "Port for the web server")
	flag.Parse()

	db, err := InitDB(*dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	if *migrate {
		MigrateFlights(db)
		return
	}
	defer db.Close()

	if *serve {
		fmt.Printf("Aviation Accident API & Web Server\n")
		fmt.Printf("Database: %s\n", *dbPath)
		fmt.Println("-------------------------------")
		
		if *flights {
			fmt.Println("-> Starting background Flight Scraper...")
			scraper := NewFlightScraper(*proxy)
			
			// Generate a massive list of popular global routes
			airports := []string{"LHR", "JFK", "CDG", "DXB", "FRA", "SIN", "HND", "LAX", "SYD", "YYZ", "AMS", "IST", "MAD", "SFO"}
			var routes [][3]string
			dateOffsets := []int{30, 60, 90} 
			for _, origin := range airports {
				for _, dest := range airports {
					if origin != dest {
						for _, offset := range dateOffsets {
							dateStr := time.Now().AddDate(0, 0, offset).Format("2006-01-02")
							routes = append(routes, [3]string{origin, dest, dateStr})
						}
					}
				}
			}
			fmt.Printf("-> Generated %d route combinations to scrape.\n", len(routes))
			go scraper.StartBackgroundWorker(db, routes)
		}
		
		StartServer(db, *port)
		return
	}

	fmt.Printf("Aviation Accident Scraper\n")
	fmt.Printf("Database: %s\n", *dbPath)
	fmt.Println("-------------------------------")
	fmt.Println("Database initialized successfully.")
	fmt.Println("Starting scrapers... (Press Ctrl+C to stop)")

	if *asn {
		fmt.Printf("-> Scraping ASN from %d to %d\n", *startYear, *endYear)
		ScrapeASN(db, *startYear, *endYear)
	}

	if *wikidata {
		fmt.Printf("-> Scraping Global Data from Wikidata\n")
		ScrapeWikidata(db)
	}

	if *b3a {
		fmt.Printf("-> Scraping B3A from %d to %d\n", *startYear, *endYear)
		ScrapeB3A(db, *startYear, *endYear)
	}

	if *flights {
		fmt.Println("-> Running Flight Scraper (Blocking mode)")
		scraper := NewFlightScraper(*proxy)
		
		// Generate a massive list of popular global routes
		airports := []string{"LHR", "JFK", "CDG", "DXB", "FRA", "SIN", "HND", "LAX", "SYD", "YYZ", "AMS", "IST", "MAD", "SFO"}
		var routes [][3]string
		
		// Scrape for dates 1 month, 2 months, and 3 months ahead
		dateOffsets := []int{30, 60, 90} 
		
		for _, origin := range airports {
			for _, dest := range airports {
				if origin != dest {
					for _, offset := range dateOffsets {
						dateStr := time.Now().AddDate(0, 0, offset).Format("2006-01-02")
						routes = append(routes, [3]string{origin, dest, dateStr})
					}
				}
			}
		}
		
		fmt.Printf("-> Generated %d route combinations to scrape.\n", len(routes))
		scraper.StartBackgroundWorker(db, routes) // This blocks
	}

	fmt.Println("-------------------------------")
	fmt.Println("Scraping finished.")
	os.Exit(0)
}
