package unary

// trackpf: this file is a trackpf addition (not in upstream). It exposes the
// authenticated session (cookies + crumb) for Yahoo endpoints other than
// /v7/finance/quote, e.g. quoteSummary and fundamentals-timeseries.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// GetJSON issues an authenticated GET for path (relative to the base URL) and
// decodes the JSON response into out. Like getQuotes, it refreshes the session
// and retries at most once when Yahoo rejects the request.
func (u *UnaryAPI) GetJSON(path string, params url.Values, out any) error {
	return u.getJSONAttempt(path, params, out, true)
}

func (u *UnaryAPI) getJSONAttempt(path string, params url.Values, out any, allowRetry bool) error {
	if u.crumb == "" && len(u.cookies) == 0 {
		u.loadSessionFromCache()
	}

	reqURL, err := url.Parse(u.baseURL + path)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	q := reqURL.Query()
	for k, vs := range params {
		q[k] = vs
	}
	q.Set("lang", "en-US")
	q.Set("region", "US")
	q.Set("corsDomain", "finance.yahoo.com")
	if u.crumb != "" {
		q.Set("crumb", u.crumb)
	}
	reqURL.RawQuery = q.Encode()

	req, _ := http.NewRequest(http.MethodGet, reqURL.String(), nil)
	req.Header.Set("Authority", "query1.finance.yahoo.com")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", defaultAcceptLang)
	req.Header.Set("Origin", u.baseURL)
	req.Header.Set("User-Agent", defaultUserAgent)
	for _, cookie := range u.cookies {
		req.AddCookie(cookie)
	}

	resp, err := u.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	// 404 means the symbol has no such data; a session refresh won't help.
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("not found: %d", resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		if !allowRetry {
			return fmt.Errorf("unexpected response after session refresh: %d", resp.StatusCode)
		}
		if err := u.refreshSession(); err != nil {
			return fmt.Errorf("session refresh failed: %w", err)
		}
		u.saveSessionToCache()
		return u.getJSONAttempt(path, params, out, false)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected response: %d", resp.StatusCode)
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}
	return nil
}
