package web

import (
	"net/http"
	"time"
)

// Probe is the container health check: 0 when url answers 200.
func Probe(url string) int {
	res, err := (&http.Client{Timeout: 3 * time.Second}).Get(url)
	if err != nil {
		return 1
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
