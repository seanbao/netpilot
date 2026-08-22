package appservice

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

func validateProfileContentInput(content string) error {
	if len(content) > MaxProfileContentBytes {
		return fmt.Errorf("%w: profile content exceeds %d bytes", ErrProfileContentTooLarge, MaxProfileContentBytes)
	}
	if !utf8.ValidString(content) {
		return errors.New("content must be valid UTF-8")
	}
	if strings.TrimSpace(content) == "" {
		return errors.New("content is required")
	}
	return nil
}

type profileContentContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r profileContentContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.reader.Read(p)
	if cancelled := r.ctx.Err(); cancelled != nil {
		return 0, cancelled
	}
	return n, err
}

func readProfileContent(ctx context.Context, reader io.Reader) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Bound the stream itself, including files that grow while being read.
	// A size check followed by ReadFile would leave that race unbounded.
	body, err := io.ReadAll(io.LimitReader(profileContentContextReader{ctx, reader}, MaxProfileContentBytes+1))
	if err != nil {
		return "", err
	}
	content := string(body)
	if err := validateProfileContentInput(content); err != nil {
		return "", err
	}
	return content, nil
}

func readProfileContentFile(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("read profile file: %w", err)
	}
	defer file.Close()
	content, err := readProfileContent(ctx, file)
	if err != nil {
		return "", fmt.Errorf("read profile file: %w", err)
	}
	return content, nil
}
