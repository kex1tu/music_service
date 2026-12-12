// passwordhash reads a password from stdin and writes its bcrypt hash.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"music-manager/internal/core/auth"
)

func main() {
	b, err := io.ReadAll(io.LimitReader(os.Stdin, 4<<10))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) < 8 || utf8.RuneCountInString(password) > 72 {
		fmt.Fprintln(os.Stderr, "password must contain 8–72 characters")
		os.Exit(1)
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(hash)
}
