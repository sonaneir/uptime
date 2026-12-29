package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/sonaneir/uptime/internal/auth"
)

// readPassword reads one line. A terminal does not show what is typed, so the password is asked twice.
func readPassword(in *os.File, prompt io.Writer) (string, error) {
	fd := int(in.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read password: %w", err)
		}

		return strings.TrimRight(line, "\r\n"), nil
	}

	var passwords [2]string
	for i, text := range []string{"New password: ", "Repeat it: "} {
		_, _ = fmt.Fprint(prompt, text)
		password, err := term.ReadPassword(fd)
		_, _ = fmt.Fprintln(prompt)
		if err != nil {
			return "", fmt.Errorf("read password: %w", err)
		}
		passwords[i] = string(password)
	}

	if passwords[0] != passwords[1] {
		return "", errors.New("the passwords are different")
	}

	return passwords[0], nil
}

// passwordCommand prints the setting for .env. A hash has $ inside, and the quotes protect it.
func passwordCommand(password string, out io.Writer) error {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(out, "UPTIME_ADMIN_PASSWORD_HASH='%s'\n", hash)

	return err
}
