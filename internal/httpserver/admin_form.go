package httpserver

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sonaneir/uptime/internal/monitor"
	"github.com/sonaneir/uptime/internal/storage"
)

// maxFormNumber is more than any field needs and fits into every column.
const maxFormNumber = 10000

// formField is one input of a form.
type formField struct {
	Name, Label, Hint string
	Class             string
	Required, Number  bool
	Type              string       // of the input, text when empty
	Options           []formOption // makes the field a list

	Value, Error string
}

type formOption struct {
	Value, Label string
}

// monitorFields have the same names as in the monitors file.
var monitorFields = []formField{
	{Name: "name", Label: "Name", Hint: "Visitors see it on the status page.", Class: "wide", Required: true},
	{Name: "type", Label: "What to check", Class: "wide", Options: []formOption{
		{"http", "Website or API (http)"},
		{"tcp", "Port (tcp)"},
		{"dns", "Domain name (dns)"},
		{"tls", "Certificate (tls)"},
	}},
	{
		Name: "target", Label: "Address", Class: "wide", Required: true,
		Hint: "https://example.com for a website, example.com:443 for a port or a certificate, example.com for a domain name.",
	},
	{Name: "interval", Label: "Check every", Hint: "30s, 5m or 12h"},
	{Name: "timeout", Label: "Time limit", Hint: "shorter than the interval"},
	{Name: "failure_threshold", Label: "Down after", Hint: "failures in a row", Number: true},
	{Name: "recovery_threshold", Label: "Up after", Hint: "successes in a row", Number: true},
	{Name: "expected_status", Label: "Expected status", Hint: "200 when empty", Class: "only-http", Number: true},
	{Name: "cert_expiry_days", Label: "Days before expiry", Hint: "14 when empty", Class: "only-tls", Number: true},
}

// adminForm is the data of templates/form.html.
type adminForm struct {
	Title, Action, Submit string
	Section               string // of the menu
	Cancel                string // address
	Fields                []formField
}

// setFields fills in the values and shows the message under the field wrong.
func (form *adminForm) setFields(fields []formField, values map[string]string, wrong, message string) {
	for _, f := range fields {
		f.Value = values[f.Name]
		if f.Name == wrong {
			f.Error = message
		}
		form.Fields = append(form.Fields, f)
	}
}

// newMonitorForm returns the form for a new monitor when id is 0. The message is shown under the field wrong.
func newMonitorForm(id int64, values map[string]string, wrong, message string) adminForm {
	form := adminForm{
		Title: "Add a monitor", Action: adminPath + "/monitors", Submit: "Add monitor", Section: "monitors", Cancel: adminPath,
	}
	if id != 0 {
		form.Title, form.Action, form.Submit = "Edit the monitor", adminPath+"/monitors/"+strconv.FormatInt(id, 10), "Save"
	}
	form.setFields(monitorFields, values, wrong, message)

	return form
}

// formValues returns the text for every field. A new monitor gets the defaults.
func formValues(in monitor.Input) map[string]string {
	number := func(n int) string {
		if n == 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	duration := func(text, fallback string) string {
		d, err := time.ParseDuration(text)
		if err != nil {
			return fallback
		}
		return intervalText(d)
	}

	if in.FailureThreshold == 0 {
		in.FailureThreshold, in.RecoveryThreshold = 3, 2
	}

	return map[string]string{
		"name":               in.Name,
		"type":               in.Type,
		"target":             in.Target,
		"interval":           duration(in.Interval, "1m"),
		"timeout":            duration(in.Timeout, "10s"),
		"failure_threshold":  number(in.FailureThreshold),
		"recovery_threshold": number(in.RecoveryThreshold),
		"expected_status":    number(in.ExpectedStatus),
		"cert_expiry_days":   number(in.CertExpiryDays),
	}
}

func readForm(r *http.Request) (monitor.Monitor, error) {
	in := monitor.Input{
		Name:     strings.TrimSpace(r.PostFormValue("name")),
		Type:     r.PostFormValue("type"),
		Target:   strings.TrimSpace(r.PostFormValue("target")),
		Interval: strings.TrimSpace(r.PostFormValue("interval")),
		Timeout:  strings.TrimSpace(r.PostFormValue("timeout")),
	}

	numbers := map[string]*int{"failure_threshold": &in.FailureThreshold, "recovery_threshold": &in.RecoveryThreshold}
	// The other fields for one kind of check are hidden, but the browser still sends them.
	switch monitor.Type(in.Type) {
	case monitor.TypeHTTP:
		numbers["expected_status"] = &in.ExpectedStatus
	case monitor.TypeTLS:
		numbers["cert_expiry_days"] = &in.CertExpiryDays
	}

	for name, dst := range numbers {
		text := strings.TrimSpace(r.PostFormValue(name))
		if text == "" {
			continue
		}

		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > maxFormNumber {
			return monitor.Monitor{}, &monitor.FieldError{Field: name, Err: fmt.Errorf("must be a whole number from 1 to %d", maxFormNumber)}
		}
		*dst = n
	}

	return in.Monitor()
}

// formError returns the field to fix and a message for it, or false when the error is not about the input.
func formError(err error) (field, message string, ok bool) {
	if errors.Is(err, storage.ErrDuplicateName) {
		return "name", "This name is already used", true
	}

	var fieldErr *monitor.FieldError
	if !errors.As(err, &fieldErr) {
		return "", "", false
	}

	// The innermost error is the cause without the name and the value of the field, which the form already shows.
	cause := fieldErr.Err
	for next := errors.Unwrap(cause); next != nil; next = errors.Unwrap(cause) {
		cause = next
	}
	message = strings.TrimPrefix(cause.Error(), "time: ")

	return fieldErr.Field, strings.ToUpper(message[:1]) + message[1:], true
}
