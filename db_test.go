package main

import (
	"path/filepath"
	"testing"
)

func TestInsertAccidentMergesOnlyRealMatches(t *testing.T) {
	const day = "2020-03-04"
	existing := Accident{Date: day, AircraftModel: "Boeing 737-800", Operator: "Alpha Air", SourceURL: "https://a.example/1"}
	cases := []struct {
		name            string
		model, operator string
		rows            int
	}{
		{"same model", "Boeing 737", "", 1},
		{"same operator", "Airbus A320", "Alpha Airlines", 1},
		{"other model, no operator", "Airbus A320", "", 2},
		{"no model, other operator", "", "Beta Air", 2},
		{"nothing known", "", "", 2},
		{"percent sign is text", "% Airbus", "", 2},
		{"underscore is text", "_ Airbus", "", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, err := InitDB(filepath.Join(t.TempDir(), "test.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			for _, a := range []Accident{existing, {Date: day, AircraftModel: tc.model, Operator: tc.operator, SourceURL: "https://b.example/2"}} {
				if err := InsertAccident(db, a); err != nil {
					t.Fatal(err)
				}
			}
			var rows int
			if err := db.QueryRow(`SELECT COUNT(*) FROM accidents`).Scan(&rows); err != nil {
				t.Fatal(err)
			}
			if rows != tc.rows {
				t.Errorf("rows = %d, want %d", rows, tc.rows)
			}
		})
	}
}
