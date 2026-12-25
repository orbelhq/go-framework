package orbel

import (
	"bytes"
	"log/slog"
	"testing"
	"time"
)

func TestTheJSONLogHasAnObjectPerLineWithItsTimeInUTC(t *testing.T) {
	var log bytes.Buffer

	logger, err := newLogger(&log, "info", "json")
	if err != nil {
		t.Fatal(err)
	}

	abroad := time.Date(2026, 12, 25, 9, 30, 0, 0, time.FixedZone("Tokyo", 9*60*60))
	record := slog.NewRecord(abroad, slog.LevelInfo, "request", 0)
	record.AddAttrs(slog.Group("order", slog.Time("time", abroad)), slog.String("time", "noon"))

	const want = `{"time":"2026-12-25T00:30:00Z","level":"INFO","msg":"request",` +
		`"order":{"time":"2026-12-25T09:30:00+09:00"},"time":"noon"}` + "\n"
	if err := logger.Handler().Handle(t.Context(), record); err != nil || log.String() != want {
		t.Errorf("log = %s, %v, want %s", log.String(), err, want)
	}
}

func TestAnUnknownFormatOfTheLogIsRefused(t *testing.T) {
	const want = `orbel: unknown LOG_FORMAT "xml": use text or json`
	if _, err := newLogger(new(bytes.Buffer), "info", "xml"); err == nil || err.Error() != want {
		t.Errorf("newLogger = %v, want %s", err, want)
	}
}
