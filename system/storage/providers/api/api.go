// File: system/storage/providers/api/api.go
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"farmer/internal/logger"
	"farmer/system/storage"
)

// APIStore implements storage.DataStore interface for RESTful APIs.
// It maps storage operations to HTTP methods (GET, PUT, DELETE).
type APIStore struct {
	client  *http.Client
	baseURL string
	headers map[string]string
}

// Initialize configures the API store.
// Properties:
// - "baseURL": The root URL of the API (e.g., "https://api.example.com/v1/storage")
// - "timeout": Request timeout in seconds (default: 10)
// - "headers": A map of static headers (e.g., {"Authorization": "Bearer ..."})
func (s *APIStore) Initialize(properties map[string]interface{}) error {
	// 1. Base URL
	baseURL, ok := properties["baseURL"].(string)
	if !ok || baseURL == "" {
		return fmt.Errorf("APIStore: 'baseURL' property is required")
	}
	// Remove trailing slash for consistency
	s.baseURL = strings.TrimSuffix(baseURL, "/")

	// 2. Timeout
	timeoutSec := 10
	if t, ok := properties["timeout"].(int); ok {
		timeoutSec = t
	} else if t, ok := properties["timeout"].(float64); ok { // JSON numbers are floats
		timeoutSec = int(t)
	}

	// 3. Headers
	s.headers = make(map[string]string)
	if h, ok := properties["headers"].(map[string]interface{}); ok {
		for k, v := range h {
			if strVal, ok := v.(string); ok {
				s.headers[k] = strVal
			}
		}
	}

	s.client = &http.Client{
		Timeout: time.Duration(timeoutSec) * time.Second,
	}

	logger.Info("APIStore initialized.", "url", s.baseURL)
	return nil
}

func (s *APIStore) Type() string { return "api" }

// Helper to construct request
func (s *APIStore) newRequest(method, collection, key string, body io.Reader) (*http.Request, error) {
	// Path construction: baseURL + collection + key
	// Example: https://api.com/storage/users/user-123
	path := fmt.Sprintf("%s/%s", s.baseURL, collection)
	if key != "" {
		path = fmt.Sprintf("%s/%s", path, key)
	}

	req, err := http.NewRequest(method, path, body)
	if err != nil {
		return nil, err
	}

	// Set Headers
	req.Header.Set("User-Agent", "Farmer-CLI/1.0")
	for k, v := range s.headers {
		req.Header.Set(k, v)
	}

	return req, nil
}

// Get performs HTTP GET
func (s *APIStore) Get(collection string, key string) ([]byte, error) {
	req, err := s.newRequest("GET", collection, key, nil)
	if err != nil {
		return nil, err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("api request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, storage.ErrKeyNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("api returned error: %s", resp.Status)
	}

	return io.ReadAll(resp.Body)
}

// Set performs HTTP PUT with data in body
func (s *APIStore) Set(collection string, key string, value []byte) error {
	req, err := s.newRequest("PUT", collection, key, bytes.NewReader(value))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("api request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("api returned error: %s", resp.Status)
	}
	return nil
}

// Delete performs HTTP DELETE
func (s *APIStore) Delete(collection string, key string) error {
	req, err := s.newRequest("DELETE", collection, key, nil)
	if err != nil {
		return err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("api request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return storage.ErrKeyNotFound
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("api returned error: %s", resp.Status)
	}
	return nil
}

// List performs HTTP GET on the collection root with a prefix query param.
// Expected response: JSON array of strings ["key1", "key2", ...]
func (s *APIStore) List(collection string, prefix string) ([]string, error) {
	req, err := s.newRequest("GET", collection, "", nil)
	if err != nil {
		return nil, err
	}

	// Add Query Params
	q := req.URL.Query()
	if prefix != "" {
		q.Add("prefix", prefix)
	}
	q.Add("list", "true") // Convention to indicate listing mode if needed
	req.URL.RawQuery = q.Encode()

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("api request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, storage.ErrCollectionNotFound
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("api returned error: %s", resp.Status)
	}

	var keys []string
	if err := json.NewDecoder(resp.Body).Decode(&keys); err != nil {
		return nil, fmt.Errorf("failed to decode key list from api: %w", err)
	}

	return keys, nil
}

func (s *APIStore) Close() error {
	s.client.CloseIdleConnections()
	return nil
}
