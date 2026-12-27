// Package acta talks to ActaTempus over its MCP service (POST /mcp, JSON-RPC,
// API key as Bearer). The contract is ActaTempus docu/agent-bridge.md.
package acta

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"slices"
	"strings"
	"time"
)

const maxAnswer = 8 << 20

// Client calls one ActaTempus server with one key.
type Client struct {
	endpoint string
	key      string
	agent    string
	http     *http.Client
}

// New checks the address and returns a client. version goes into the
// User-Agent, whose name ActaTempus shows as the source of an entry.
func New(baseURL, key, version string) (*Client, error) {
	base, err := baseOf(baseURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(key) == "" {
		return nil, ErrNoKey
	}
	return &Client{
		endpoint: base + "/mcp",
		key:      strings.TrimSpace(key),
		agent:    agentName(version),
		http: &http.Client{
			Timeout: 20 * time.Second,
			// The key must never follow a redirect to another place.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Endpoint is the address that the client calls.
func (c *Client) Endpoint() string { return c.endpoint }

func agentName(version string) string { return "ActaTempusDesktop/" + version }

// baseOf checks an address that a person entered and returns it without what
// the calls put behind it.
func baseOf(address string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" {
		return "", errors.New("Die Adresse von ActaTempus ist ungültig.")
	}
	if !isSafe(u) {
		return "", errors.New("Die Adresse von ActaTempus muss mit https:// beginnen.")
	}
	return origin(u) + strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), "/mcp"), nil
}

func origin(u *url.URL) string { return u.Scheme + "://" + u.Host }

// isSafe: a key may go there. The way is encrypted or does not leave this
// computer.
func isSafe(u *url.URL) bool {
	return u.Scheme == "https" || (u.Scheme == "http" && isLoopback(u.Hostname()))
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// ErrNoKey says that no API key is stored.
var ErrNoKey = errors.New("Es ist kein API-Schlüssel hinterlegt.")

// ErrKeyRefused says that the key does not work, or no longer.
var ErrKeyRefused = errors.New("ActaTempus nimmt den API-Schlüssel nicht an. Er ist falsch, abgelaufen oder gesperrt.")

// Refusal is a rule of ActaTempus that an otherwise good call broke, such as
// an overlap. Nothing was written, and the same request id would only return
// the same refusal again.
type Refusal struct {
	Reason  string
	Message string
}

func (r *Refusal) Error() string { return r.Message }

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type rpcResponse struct {
	Result *struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Structured json.RawMessage `json:"structuredContent"`
		IsError    bool            `json:"isError"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// call runs a tool and decodes its structured answer into out.
func (c *Client) call(ctx context.Context, tool string, args, out any) error {
	body, err := json.Marshal(rpcRequest{"2.0", 1, "tools/call", map[string]any{"name": tool, "arguments": args}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	req.Header.Set("User-Agent", c.agent)
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("ActaTempus ist nicht erreichbar: %w", cause(err))
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("Die Antwort von ActaTempus brach ab: %w", cause(err))
	}
	if err := statusError(res); err != nil {
		return err
	}
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		data = lastEvent(data)
	}
	var answer rpcResponse
	if err := json.Unmarshal(data, &answer); err != nil {
		return errors.New("Unter dieser Adresse antwortet kein ActaTempus.")
	}
	if answer.Error != nil {
		// An unknown tool: the key lacks the right for it.
		if answer.Error.Code == -32602 || answer.Error.Code == -32601 {
			return &Refusal{Reason: "right", Message: fmt.Sprintf("Der API-Schlüssel darf das nicht (%s).", tool)}
		}
		return errors.New("ActaTempus: " + answer.Error.Message)
	}
	if answer.Result == nil {
		return errors.New("ActaTempus hat leer geantwortet.")
	}
	var verdict struct {
		OK      *bool  `json:"ok"`
		Reason  string `json:"reason"`
		Message string `json:"message"`
	}
	if len(answer.Result.Structured) > 0 {
		_ = json.Unmarshal(answer.Result.Structured, &verdict)
	}
	if verdict.OK != nil && !*verdict.OK {
		return &Refusal{Reason: verdict.Reason, Message: verdict.Message}
	}
	if answer.Result.IsError {
		text := "ActaTempus hat den Aufruf abgelehnt."
		if len(answer.Result.Content) > 0 && answer.Result.Content[0].Text != "" {
			text = answer.Result.Content[0].Text
		}
		return &Refusal{Reason: "invalid", Message: text}
	}
	if err := json.Unmarshal(answer.Result.Structured, out); err != nil {
		return fmt.Errorf("Die Antwort von ActaTempus passt nicht: %w", err)
	}
	return nil
}

func statusError(res *http.Response) error {
	switch res.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		return ErrKeyRefused
	case http.StatusNotFound:
		return errors.New("Der MCP-Dienst ist dort nicht eingeschaltet (Admin → Einstellungen), oder die Adresse stimmt nicht.")
	case http.StatusTooManyRequests:
		return errors.New("Zu viele Anfragen an ActaTempus. Bitte kurz warten.")
	}
	return fmt.Errorf("ActaTempus antwortet mit HTTP %d.", res.StatusCode)
}

// cause drops the method and address that *url.Error puts in front.
func cause(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		if u.Timeout() {
			return errors.New("Zeitüberschreitung")
		}
		return u.Err
	}
	return err
}

// Unsent reports whether the call surely never reached ActaTempus: there was
// no connection to send it on.
func Unsent(err error) bool {
	var op *net.OpError
	var dns *net.DNSError
	return errors.As(err, &dns) || (errors.As(err, &op) && op.Op == "dial")
}

// lastEvent returns the data of the last server-sent event.
func lastEvent(stream []byte) []byte {
	var last, cur []byte
	sc := bufio.NewScanner(bytes.NewReader(stream))
	sc.Buffer(nil, maxAnswer)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			if cur != nil {
				last, cur = cur, nil
			}
			continue
		}
		if d, ok := bytes.CutPrefix(line, []byte("data:")); ok {
			cur = append(cur, bytes.TrimPrefix(d, []byte(" "))...)
		}
	}
	if cur != nil {
		return cur
	}
	return last
}

// Who is the person and organisation behind a key.
type Who struct {
	Person struct {
		Name     string `json:"name"`
		Initials string `json:"initials"`
	} `json:"person"`
	Organisation struct {
		Name string `json:"name"`
	} `json:"organisation"`
	Rights      []string `json:"rights"`
	WriteWindow struct {
		Days      int  `json:"days"`
		Unlimited bool `json:"unlimited"`
	} `json:"writeWindow"`
	Key struct {
		Name      string `json:"name"`
		ExpiresAt string `json:"expiresAt"`
	} `json:"key"`
}

// The rights of a key that matter here.
const (
	RightRead     = "read"
	RightDescribe = "describe"
	RightBook     = "book"
	RightClock    = "clock"
)

// May reports whether the key has a right.
func (w Who) May(right string) bool { return slices.Contains(w.Rights, right) }

// CanBook reports whether the key may create entries and steer the timer.
func (w Who) CanBook() bool { return w.May(RightBook) }

// Writable reports whether the key may book on the day that began at start.
func (w Who) Writable(start, now time.Time) bool {
	y, m, d := now.Date()
	oldest := time.Date(y, m, d-w.WriteWindow.Days, 0, 0, 0, 0, now.Location())
	return w.CanBook() && !start.After(now) && (w.WriteWindow.Unlimited || !start.Before(oldest))
}

// WhoAmI checks the key.
func (c *Client) WhoAmI(ctx context.Context) (Who, error) {
	var w Who
	return w, c.call(ctx, "whoami", struct{}{}, &w)
}

// Project takes bookings.
type Project struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Customer *string `json:"customer"`
	Status   string  `json:"status"`
}

// Activity is a kind of work.
type Activity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Catalog is what an entry can be booked on.
type Catalog struct {
	Projects   []Project  `json:"projects"`
	Activities []Activity `json:"activities"`
}

// Catalog lists the active projects and the activities.
func (c *Client) Catalog(ctx context.Context) (Catalog, error) {
	var out Catalog
	return out, c.call(ctx, "list_projects", struct{}{}, &out)
}

// Entry is a booked entry.
type Entry struct {
	ID          string    `json:"id"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	ProjectID   string    `json:"projectId"`
	Project     string    `json:"project"`
	Customer    *string   `json:"customer"`
	ActivityID  *string   `json:"activityId"`
	Activity    *string   `json:"activity"`
	Description string    `json:"description"`
}

// Timer is the person's running timer.
type Timer struct {
	Running bool `json:"running"`
	// Here: it runs in the organisation of the key. Only then the rest is known.
	Here        bool      `json:"here"`
	Version     int64     `json:"version"`
	ProjectID   string    `json:"projectId"`
	Project     string    `json:"project"`
	ActivityID  *string   `json:"activityId"`
	Activity    *string   `json:"activity"`
	Description string    `json:"description"`
	Since       time.Time `json:"since"`
	State       string    `json:"state"` // running, paused
	// ElapsedSec is without the pauses, when the answer was made.
	ElapsedSec *int64 `json:"elapsedSec"`
}

// Clock is the attendance of a day that is recorded with the Stempeluhr.
type Clock struct {
	Sessions []Session `json:"sessions"`
	// Unresolved: an earlier day has no end yet. Only ActaTempus itself can
	// settle that.
	Unresolved bool `json:"unresolved"`
}

// In returns the presence that goes on, or nil.
func (c *Clock) In() *Session {
	if c == nil || len(c.Sessions) == 0 || c.Sessions[len(c.Sessions)-1].End != nil {
		return nil
	}
	return &c.Sessions[len(c.Sessions)-1]
}

// Session is one presence; without End the person is still there.
type Session struct {
	Start time.Time  `json:"start"`
	End   *time.Time `json:"end"`
}

// Day is what is booked on a day.
type Day struct {
	Entries []Entry `json:"entries"`
	Timer   Timer   `json:"timer"`
	Worked  struct {
		// Mode says where working time comes from: entries or clock.
		Mode string `json:"mode"`
	} `json:"worked"`
	// Clock is the attendance of the day in the mode clock.
	Clock *Clock `json:"clock"`
}

// Day reads a day, written 2026-12-25.
func (c *Client) Day(ctx context.Context, day string) (Day, error) {
	var d Day
	return d, c.call(ctx, "get_day", map[string]string{"day": day}, &d)
}

// Entries lists what is booked from one day to another, both counting.
func (c *Client) Entries(ctx context.Context, from, to string) ([]Entry, error) {
	var out []Entry
	args := map[string]string{"from": from, "to": to}
	for {
		var page struct {
			Entries    []Entry `json:"entries"`
			NextCursor *string `json:"nextCursor"`
		}
		if err := c.call(ctx, "list_entries", args, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Entries...)
		if page.NextCursor == nil || *page.NextCursor == "" || len(page.Entries) == 0 {
			return out, nil
		}
		args["cursor"] = *page.NextCursor
	}
}

// NewTimer is a timer to start.
type NewTimer struct {
	RequestID   string
	Start       time.Time
	ProjectID   string
	ActivityID  string
	Description string
}

// StartTimer starts the person's timer.
func (c *Client) StartTimer(ctx context.Context, t NewTimer) (Timer, error) {
	args := map[string]any{
		"requestId":   t.RequestID,
		"projectId":   t.ProjectID,
		"start":       t.Start.Format(time.RFC3339),
		"description": t.Description,
	}
	if t.ActivityID != "" {
		args["activityId"] = t.ActivityID
	}
	var out struct {
		Timer Timer `json:"timer"`
	}
	err := c.call(ctx, "start_timer", args, &out)
	return out.Timer, err
}

// StopTimer stops the timer in the version read and books it up to end. It
// returns the entries, one for each stretch between two pauses.
func (c *Client) StopTimer(ctx context.Context, requestID string, version int64, end time.Time) ([]Entry, error) {
	var out struct {
		Entries []Entry `json:"entries"`
	}
	err := c.call(ctx, "stop_timer", map[string]any{
		"requestId": requestID, "version": version, "end": end.Format(time.RFC3339),
	}, &out)
	return out.Entries, err
}

// DescribeTimer replaces the text of the timer in the version read.
func (c *Client) DescribeTimer(ctx context.Context, requestID string, version int64, text string) (Timer, error) {
	var out struct {
		Timer Timer `json:"timer"`
	}
	err := c.call(ctx, "describe_timer", map[string]any{
		"requestId": requestID, "version": version, "description": text,
	}, &out)
	return out.Timer, err
}

// ClockIn stamps in.
func (c *Client) ClockIn(ctx context.Context, requestID string, at time.Time) (*Clock, error) {
	return c.stamp(ctx, "clock_in", requestID, at)
}

// ClockOut stamps out.
func (c *Client) ClockOut(ctx context.Context, requestID string, at time.Time) (*Clock, error) {
	return c.stamp(ctx, "clock_out", requestID, at)
}

func (c *Client) stamp(ctx context.Context, tool, requestID string, at time.Time) (*Clock, error) {
	var out struct {
		Clock *Clock `json:"clock"`
	}
	err := c.call(ctx, tool, map[string]string{"requestId": requestID, "at": at.Format(time.RFC3339)}, &out)
	return out.Clock, err
}

// NewEntry is an entry to book. RequestID makes a retry safe: the same id
// never books twice.
type NewEntry struct {
	RequestID   string
	Start, End  time.Time
	ProjectID   string
	ActivityID  string
	Description string
}

// Booked is the answer to a booking.
type Booked struct {
	Entry       Entry  `json:"entry"`
	OperationID string `json:"operationId"`
}

// Book creates an entry. An error of type *Refusal means nothing was written.
func (c *Client) Book(ctx context.Context, e NewEntry) (Booked, error) {
	args := map[string]any{
		"requestId":   e.RequestID,
		"projectId":   e.ProjectID,
		"start":       e.Start.Format(time.RFC3339),
		"end":         e.End.Format(time.RFC3339),
		"description": e.Description,
	}
	if e.ActivityID != "" {
		args["activityId"] = e.ActivityID
	}
	var out Booked
	return out, c.call(ctx, "create_entry", args, &out)
}

// Revert takes back an operation of this key.
func (c *Client) Revert(ctx context.Context, requestID, operationID string) error {
	var out struct{}
	return c.call(ctx, "revert_change", map[string]string{"requestId": requestID, "operationId": operationID}, &out)
}

// Attach puts a picture to an entry of the person. This is no tool: a file
// has no place in JSON.
func (c *Client) Attach(ctx context.Context, entryID, filename string, jpeg []byte) error {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {multipart.FileContentDisposition("file", filename)},
		"Content-Type":        {"image/jpeg"},
	})
	if err != nil {
		return err
	}
	if _, err := part.Write(jpeg); err != nil {
		return err
	}
	if err := form.Close(); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.endpoint+"/entries/"+url.PathEscape(entryID)+"/documents", &body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("User-Agent", c.agent)
	patient := *c.http
	patient.Timeout = 0 // ctx decides: a file takes longer than a question
	res, err := patient.Do(req)
	if err != nil {
		return fmt.Errorf("ActaTempus ist nicht erreichbar: %w", cause(err))
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK {
		return nil
	}
	var refused struct {
		Reason  string `json:"error"`
		Message string `json:"message"`
	}
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	isJSON := json.Unmarshal(data, &refused) == nil && refused.Message != ""
	switch {
	case !isJSON && (res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusMethodNotAllowed):
		return errors.New("Dieses ActaTempus nimmt noch keine Bilder an; es braucht eine neuere Version.")
	case !isJSON || res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusTooManyRequests:
		return statusError(res)
	}
	return &Refusal{Reason: refused.Reason, Message: refused.Message}
}
