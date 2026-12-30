package directory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

var (
	ErrUnknown     = errors.New("no such person")
	ErrUnavailable = errors.New("the account lookup gave no clear answer")
)

type Person struct {
	Sub      string `json:"sub"`
	Username string `json:"username"`
	Active   bool   `json:"active"`
	Allowed  bool   `json:"allowed"`
}

// Client asks the sign-in service about one person, also one who never signed in to koshpal.
type Client struct {
	url, key string
	http     *http.Client
}

func New(address, key string) *Client {
	return &Client{url: address, key: key, http: &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) ByUsername(ctx context.Context, name string) (Person, error) {
	return c.get(ctx, url.Values{"username": {name}})
}

func (c *Client) BySub(ctx context.Context, sub string) (Person, error) {
	return c.get(ctx, url.Values{"sub": {sub}})
}

func (c *Client) get(ctx context.Context, q url.Values) (Person, error) {
	var p Person
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+"?"+q.Encode(), nil)
	if err != nil {
		return p, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	resp, err := c.http.Do(req)
	if err != nil {
		return p, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusBadRequest:
		return p, ErrUnknown
	default:
		return p, fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&p); err != nil || p.Sub == "" || p.Username == "" {
		return Person{}, fmt.Errorf("%w: unreadable answer", ErrUnavailable)
	}
	return p, nil
}
