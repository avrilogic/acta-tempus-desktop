package acta

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// An agent of the person may ask this computer for a day. ActaTempus takes the
// question and gives it to the request that the program keeps open there, so
// nothing ever has to reach this computer from outside.

const (
	// waitTimeout is longer than ActaTempus holds a request without a question.
	waitTimeout = 75 * time.Second
	// The agent does not wait for long either.
	answerTimeout = 10 * time.Second

	// What ActaTempus takes at most.
	maxDayBytes   = 200_000
	maxDayBlocks  = 200
	maxDayWindows = 12
	maxDayText    = 300
)

// Question is an agent that asks for a day.
type Question struct {
	ID  string `json:"id"`
	Day string `json:"day"`
	By  string `json:"by"` // what the agent's connection is called
}

// The reasons for an answer without blocks.
const (
	DayEmpty  = "nothing" // nothing was recorded
	DayFailed = "failed"  // it could not be read
)

// DayAnswer is what this computer recorded on the day of a question, or the
// reason why there is nothing.
type DayAnswer struct {
	ID     string     `json:"id"`
	Blocks []DayBlock `json:"blocks,omitempty"`
	Error  string     `json:"error,omitempty"`
}

// DayBlock is a stretch of work. Project to description are there when a rule
// of the person fits.
type DayBlock struct {
	Start       time.Time   `json:"start"`
	End         time.Time   `json:"end"`
	Minutes     int         `json:"minutes"` // at the computer
	Topic       string      `json:"topic"`
	ProjectID   string      `json:"projectId,omitempty"`
	Project     string      `json:"project,omitempty"`
	ActivityID  string      `json:"activityId,omitempty"`
	Description string      `json:"description,omitempty"`
	Windows     []DayWindow `json:"windows"` // the longest first
}

// DayWindow is a window that was in front during a block.
type DayWindow struct {
	Program string `json:"program"`
	Title   string `json:"title"`
	Minutes int    `json:"minutes"`
}

// ErrNoQuestions says that a server does not pass on questions of agents.
var ErrNoQuestions = errors.New("Dieses ActaTempus ist zu alt dafür, oder seine Schnittstelle für Agenten ist ausgeschaltet.")

// ErrTooLate says that nobody waits for an answer any more.
var ErrTooLate = errors.New("Der Agent wartet nicht mehr auf die Antwort.")

// Later says that ActaTempus wants no call for a while.
type Later struct{ Pause time.Duration }

func (*Later) Error() string { return "ActaTempus hat gerade zu viel zu tun." }

// NextQuestion keeps a request open until an agent asks. Without a question
// ActaTempus ends it after a while, and the answer is nil.
func (c *Client) NextQuestion(ctx context.Context) (*Question, error) {
	res, err := c.post(ctx, waitTimeout, "/computer/wait", []byte("{}"))
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNoContent:
		return nil, nil
	case http.StatusOK:
		var q Question
		if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&q); err != nil || q.ID == "" {
			return nil, errors.New("Unter dieser Adresse antwortet kein ActaTempus.")
		}
		return &q, nil
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return nil, ErrNoQuestions
	}
	return nil, computerError(res)
}

// Answer answers a question. A day too busy for ActaTempus loses its shortest
// blocks and windows.
func (c *Client) Answer(ctx context.Context, a DayAnswer) error {
	body, err := a.encode()
	if err != nil {
		return err
	}
	res, err := c.post(ctx, answerTimeout, "/computer/answer", body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		return nil
	case http.StatusNotFound:
		return ErrTooLate
	}
	return computerError(res)
}

func (a DayAnswer) encode() ([]byte, error) {
	a.Blocks = longest(a.Blocks, maxDayBlocks)
	for i := range a.Blocks {
		b := &a.Blocks[i]
		b.Topic, b.Project, b.Description = cut(b.Topic), cut(b.Project), cut(b.Description)
		b.Windows = append([]DayWindow{}, b.Windows...)
		for j := range b.Windows {
			b.Windows[j].Title = cut(b.Windows[j].Title)
		}
	}
	for most := maxDayWindows; ; most-- {
		for i := range a.Blocks {
			b := &a.Blocks[i]
			b.Windows = b.Windows[:min(max(most, 0), len(b.Windows))]
		}
		if most < 0 {
			a.Blocks = longest(a.Blocks, len(a.Blocks)*3/4)
		}
		body, err := json.Marshal(a)
		if err != nil || len(body) <= maxDayBytes || len(a.Blocks) == 0 {
			return body, err
		}
	}
}

// longest returns a copy with at most n blocks, still in order.
func longest(list []DayBlock, n int) []DayBlock {
	list = append([]DayBlock(nil), list...)
	for len(list) > n {
		short := 0
		for i, b := range list {
			if b.Minutes < list[short].Minutes {
				short = i
			}
		}
		list = append(list[:short], list[short+1:]...)
	}
	return list
}

func cut(text string) string {
	if r := []rune(text); len(r) > maxDayText {
		return string(r[:maxDayText])
	}
	return text
}

func (c *Client) post(ctx context.Context, patience time.Duration, path string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", c.agent)
	client := *c.http
	client.Timeout = patience
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ActaTempus ist nicht erreichbar: %w", cause(err))
	}
	return res, nil
}

func computerError(res *http.Response) error {
	if res.StatusCode != http.StatusTooManyRequests {
		return statusError(res)
	}
	after := strings.TrimSpace(res.Header.Get("Retry-After"))
	if s, err := strconv.Atoi(after); err == nil && s > 0 {
		return &Later{time.Duration(min(s, 86400)) * time.Second}
	}
	if at, err := http.ParseTime(after); err == nil {
		return &Later{max(0, time.Until(at))}
	}
	return &Later{}
}
