package testslog

import (
	"log/slog"
	"testing"
)

func TestBad(t *testing.T) {
	_ = slog.Default() // want `testslog: slog\.Default in a test writes to process stderr`
}

func helper() *slog.Logger {
	return slog.Default() // want `testslog: slog\.Default in a test writes to process stderr`
}

func TestGood(t *testing.T) {
	_ = slog.New(slog.NewTextHandler(t.Output(), nil))
	_ = helper
}

func ExampleGood() {
	_ = slog.Default()
}

func TestMain(m *testing.M) {
	_ = slog.Default()
	_ = m
}
