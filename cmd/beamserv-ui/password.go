package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/therealmaxo/BeamServ-UI/internal/auth"
)

// askPassword does not show what is typed, unless it comes from a pipe.
func askPassword() (password string, err error) {
	input := int(os.Stdin.Fd())
	if term.IsTerminal(input) {
		fmt.Printf("New password (at least %d characters): ", auth.MinPassword)
		raw, err := term.ReadPassword(input)
		fmt.Println()
		if err != nil {
			return "", err
		}
		password = string(raw)
	} else if password, err = bufio.NewReader(os.Stdin).ReadString('\n'); err != nil && password == "" {
		return "", err
	}
	password = strings.TrimRight(password, "\r\n")
	if utf8.RuneCountInString(password) < auth.MinPassword {
		return "", errors.New("the password is too short")
	}
	return password, nil
}
