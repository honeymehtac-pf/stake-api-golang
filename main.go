package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
)

const (
	stakeBaseURL = "https://uat-api.getstake.com/api/v1"
	stakeToken   = "ByCZc3Y2cgAM2g658UoPUhEWEv5mBxfuaVDMnrYz16f77d4a"
)

// Filters sent by PF app via JSON body
type PropertyFilters struct {
	Page         int    `json:"page"`
	PerPage      int    `json:"per_page"`
	ListingType  string `json:"listing_type"`   // "rent" or "sale"
	CountryCode  string `json:"country_code"`   // "IN", "US" etc
	Status       string `json:"status"`         // "active", "inactive"
}

// Generic response wrapper for PF app
type APIResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

// fetchFromStake calls Stake GET /properties with query params
func fetchFromStake(filters PropertyFilters) (interface{}, error) {
	// Build Stake URL with query params
	params := url.Values{}
	params.Set("page",     strconv.Itoa(filters.Page))
	params.Set("per_page", strconv.Itoa(filters.PerPage))

	// Only add optional filters if provided
	if filters.ListingType != "" {
		params.Set("listing_type", filters.ListingType)
	}
	if filters.CountryCode != "" {
		params.Set("country_code", filters.CountryCode)
	}
	if filters.Status != "" {
		params.Set("status", filters.Status)
	}

	fullURL := fmt.Sprintf("%s/properties?%s", stakeBaseURL, params.Encode())
	log.Printf("Calling Stake API: GET %s", fullURL)

	// Stake API is always GET
	req, err := http.NewRequest("GET", fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("User-Agent",    "Stake/1.0.0")
	req.Header.Set("Authorization", "Bearer "+stakeToken)
	req.Header.Set("Accept",        "application/json")
	req.Header.Set("Content-Type",  "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to call Stake API: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	log.Printf("Stake API Status: %d", resp.StatusCode)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("stake API returned status %d: %s", resp.StatusCode, string(respBytes))
	}

	var result interface{}
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return result, nil
}

// Handler for POST /properties
// PF App sends filters as JSON body
func propertiesHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// ✅ Accept POST from PF app
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(APIResponse{Success: false, Error: "method not allowed, use POST"})
		return
	}

	// ✅ Parse JSON body from PF app
	var filters PropertyFilters

	// Set defaults
	filters.Page    = 1
	filters.PerPage = 10

	if err := json.NewDecoder(r.Body).Decode(&filters); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(APIResponse{Success: false, Error: "invalid JSON body: " + err.Error()})
		return
	}

	// Validate page and per_page
	if filters.Page <= 0 {
		filters.Page = 1
	}
	if filters.PerPage <= 0 {
		filters.PerPage = 10
	}

	log.Printf("Filters received: page=%d per_page=%d listing_type=%s country_code=%s status=%s",
		filters.Page, filters.PerPage, filters.ListingType, filters.CountryCode, filters.Status)

	data, err := fetchFromStake(filters)
	if err != nil {
		log.Printf("Error fetching from Stake: %v", err)
		w.WriteHeader(http.StatusBadGateway)
		json.NewEncoder(w).Encode(APIResponse{Success: false, Error: err.Error()})
		return
	}

	json.NewEncoder(w).Encode(APIResponse{Success: true, Data: data})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/properties", propertiesHandler)

	port := ":8080"
	log.Printf("PF wrapper API running on http://localhost%s", port)
	log.Fatal(http.ListenAndServe(port, mux))
}