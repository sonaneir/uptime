package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sonaneir/uptime/internal/config"
	"github.com/sonaneir/uptime/internal/monitor"
)

const (
	applyUsage = `usage: uptime apply -f FILE [-url URL] [-token TOKEN]

  -f      file with the monitors, - reads the standard input
  -url    address of the service (UPTIME_URL, default http://localhost:8080)
  -token  API token (UPTIME_TOKEN); the variable is safer, because other users can see the flags of a process`

	defaultURL      = "http://localhost:8080"
	applyTimeout    = 30 * time.Second
	maxResponseSize = 1 << 20
)

// changes are the names of the monitors that the service has changed.
type changes struct {
	Created  []string `json:"created"`
	Updated  []string `json:"updated"`
	Disabled []string `json:"disabled"`
}

// applyCommand makes the monitors of a running service match a file. It uses the API, so it works from any computer.
func applyCommand(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("apply", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // errors are printed by main
	path := flags.String("f", "", "")
	url := flags.String("url", cmp.Or(os.Getenv("UPTIME_URL"), defaultURL), "")
	token := flags.String("token", os.Getenv("UPTIME_TOKEN"), "")

	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		_, err = fmt.Fprintln(out, applyUsage)
		return err
	}

	if err != nil {
		return fmt.Errorf("%w\n%s", err, applyUsage)
	}

	if *path == "" || flags.NArg() > 0 {
		return errors.New(applyUsage)
	}

	if *token == "" {
		return errors.New("set UPTIME_TOKEN to an API token, `uptime token create NAME` makes one")
	}

	monitors, err := readMonitors(*path, in)
	if err != nil {
		return err
	}

	done, err := sendMonitors(ctx, *url, *token, monitors)
	if err != nil {
		return err
	}

	return printChanges(out, done)
}

func readMonitors(path string, in io.Reader) ([]monitor.Monitor, error) {
	if path == "-" {
		return config.ReadMonitors(in)
	}

	return config.LoadMonitors(path)
}

// sendMonitors replaces the list of monitors of the service.
func sendMonitors(ctx context.Context, url, token string, monitors []monitor.Monitor) (changes, error) {
	inputs := make([]monitor.Input, 0, len(monitors))
	for _, m := range monitors {
		inputs = append(inputs, monitor.NewInput(m))
	}

	body, err := json.Marshal(map[string]any{"monitors": inputs})
	if err != nil {
		return changes{}, fmt.Errorf("encode monitors: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, applyTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(
		ctx, http.MethodPut, strings.TrimRight(url, "/")+"/api/v1/monitors", bytes.NewReader(body))
	if err != nil {
		return changes{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	// A redirect can turn PUT into GET, which would look like a success that changed nothing.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	resp, err := client.Do(req)
	if err != nil {
		return changes{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return changes{}, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return changes{}, responseError(resp, data)
	}

	var done changes
	if err := json.Unmarshal(data, &done); err != nil {
		return changes{}, fmt.Errorf("the answer is not from uptime, check the address: %w", err)
	}

	return done, nil
}

// responseError explains a failure with the text of the service when there is one.
func responseError(resp *http.Response, data []byte) error {
	if location := resp.Header.Get("Location"); location != "" {
		return fmt.Errorf("the address redirects to %s, use that one", location)
	}

	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(data, &body); err != nil || body.Error == "" {
		return fmt.Errorf("the service answered %s", resp.Status)
	}

	return fmt.Errorf("the service answered %s: %s", resp.Status, body.Error)
}

func printChanges(out io.Writer, done changes) error {
	var text strings.Builder

	for _, group := range []struct {
		action string
		names  []string
	}{
		{"created", done.Created},
		{"updated", done.Updated},
		{"disabled", done.Disabled},
	} {
		for _, name := range group.names {
			fmt.Fprintf(&text, "%-8s  %s\n", group.action, name)
		}
	}

	if text.Len() == 0 {
		text.WriteString("no changes\n")
	}

	_, err := io.WriteString(out, text.String())

	return err
}
