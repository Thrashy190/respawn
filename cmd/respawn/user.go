package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/Thrashy190/respawn/internal/auth"
	"github.com/Thrashy190/respawn/internal/server"
)

// userCommand manages accounts from the server, for when nobody can sign in or to add another admin.
func userCommand(args []string) error {
	if len(args) != 2 && (len(args) != 1 || args[0] != "list") {
		return errors.New("use: respawn user list | add NAME | password NAME | delete NAME")
	}
	ctx := context.Background()
	_, st, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer st.Close()

	if args[0] == "list" {
		users, err := st.Users(ctx)
		for _, u := range users {
			fmt.Printf("%-32s since %s\n", u.Username, u.CreatedAt.Format("2006-01-02"))
		}
		return err
	}

	action, name := args[0], args[1]
	switch action {
	case "add", "password":
		if action == "add" {
			if name, err = server.CleanUsername(name); err != nil {
				return err
			}
		}
		password, err := readPassword()
		if err != nil {
			return err
		}
		if err := auth.CheckPasswordRules(password, name); err != nil {
			return err
		}
		hash, err := auth.HashPassword(password)
		if err != nil {
			return err
		}
		if action == "add" {
			_, err = st.CreateUser(ctx, name, hash)
		} else {
			err = st.SetPassword(ctx, name, hash)
		}
		return about(name, err)
	case "delete":
		return about(name, st.DeleteUser(ctx, name))
	}
	return fmt.Errorf("unknown command: user %s", action)
}

func about(name string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	fmt.Println("done")
	return nil
}

// readPassword asks for a password without showing it, or reads a line when the input is not a terminal.
func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if line == "" {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fmt.Fprint(os.Stderr, "Password: ")
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return string(b), err
}
