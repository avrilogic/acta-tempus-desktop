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
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || u.Host == "" {
		return nil, errors.New("Die Adresse von ActaTempus ist ungültig.")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
		return nil, errors.New("Die Adresse von ActaTempus muss mit https:// beginnen.")
	}
	if strings.TrimSpace(key) == "" {
		return nil, ErrNoKey
	}
	return &Client{
		endpoint: u.Scheme + "://" + u.Host + strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), "/mcp") + "/mcp",
		key:      strings.TrimSpace(key),
		agent:    "ActaTempusDVR/" + version,
		http: &http.Client{
			Timeout: 20 * time.Second,
			// The key must never follow a redirect to another place.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// ErrNoKey says that no API key is stored.
var ErrNoKey = errors.New("Es ist kein API-Schlüssel hinterlegt.")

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
			return fmt.Errorf("Der API-Schlüssel darf das nicht (%s).", tool)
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
		return errors.New(text)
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
		return errors.New("ActaTempus nimmt den API-Schlüssel nicht an. Er ist falsch, abgelaufen oder gesperrt.")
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
	Rights []string `json:"rights"`
	Key    struct {
		Name      string `json:"name"`
		ExpiresAt string `json:"expiresAt"`
	} `json:"key"`
}

// CanBook reports whether the key may create entries.
func (w Who) CanBook() bool {
	for _, r := range w.Rights {
		if r == "book" {
			return true
		}
	}
	return false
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
	Activity    *string   `json:"activity"`
	Description string    `json:"description"`
}

// Day is what is booked on a day.
type Day struct {
	Entries []Entry `json:"entries"`
	Timer   struct {
		Running     bool      `json:"running"`
		Here        bool      `json:"here"`
		Project     string    `json:"project"`
		Description string    `json:"description"`
		Since       time.Time `json:"since"`
	} `json:"timer"`
	Writable bool `json:"writable"`
}

// Day reads a day, written 2026-12-25.
func (c *Client) Day(ctx context.Context, day string) (Day, error) {
	var d Day
	return d, c.call(ctx, "get_day", map[string]string{"day": day}, &d)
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
