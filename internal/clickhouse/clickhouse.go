// Package clickhouse is a minimal client for the ClickHouse HTTP interface.
package clickhouse

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to one ClickHouse database.
type Client struct {
	URL, User, Password, Database string
	HTTP                          *http.Client
}

// New returns a client with a request timeout.
func New(baseURL, user, password, database string) *Client {
	return &Client{URL: baseURL, User: user, Password: password, Database: database,
		HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Do runs a query. params become URL parameters: settings, or param_<name> for {name:Type} placeholders.
// body is the data of an INSERT; without it the query is sent as the request body.
func (c *Client) Do(ctx context.Context, query string, params map[string]string, body []byte) ([]byte, error) {
	values := url.Values{"database": {c.Database}}
	for k, v := range params {
		values.Set(k, v)
	}
	var reader io.Reader = strings.NewReader(query)
	if body != nil {
		values.Set("query", query)
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/?"+values.Encode(), reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-ClickHouse-User", c.User)
	req.Header.Set("X-ClickHouse-Key", c.Password)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		// ClickHouse errors can quote input data: keep only the error code.
		return nil, fmt.Errorf("clickhouse: status %d, exception code %s", res.StatusCode,
			res.Header.Get("X-ClickHouse-Exception-Code"))
	}
	return out, nil
}
