package statsreporter

import (
	"context"
	"log/slog"
	"sync"
	"testing"

	"github.com/SigNoz/signoz/pkg/errors"
	"github.com/SigNoz/signoz/pkg/instrumentation/instrumentationtest"
	"github.com/SigNoz/signoz/pkg/valuer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAggregateLogsCollectorFailure(t *testing.T) {
	testCases := []struct {
		name string
	}{
		{
			name: "CollectorFails_LoggedAtError",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			collectorErr := errors.New(errors.TypeInternal, errors.CodeInternal, "collector failed")
			var records []slog.Record
			providerSettings := instrumentationtest.New().ToProviderSettings()
			providerSettings.Logger = slog.New(newRecordingHandler(&records))

			aggregator := NewAggregator(providerSettings, []StatsCollector{
				statsCollectorFunc(func(context.Context, valuer.UUID) (map[string]any, error) {
					return map[string]any{"successful": "stats"}, nil
				}),
				statsCollectorFunc(func(context.Context, valuer.UUID) (map[string]any, error) {
					return nil, collectorErr
				}),
			})

			stats, err := aggregator.Aggregate(context.Background(), valuer.GenerateUUID())
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"successful": "stats"}, stats)
			require.Len(t, records, 1)
			assert.Equal(t, slog.LevelError, records[0].Level)
			assert.Equal(t, "failed to collect stats", records[0].Message)

			var loggedErr error
			records[0].Attrs(func(attr slog.Attr) bool {
				if attr.Key == "exception" {
					loggedErr, _ = attr.Value.Any().(error)
					return false
				}
				return true
			})
			require.NotNil(t, loggedErr)
			assert.Same(t, collectorErr, loggedErr)
		})
	}
}

type statsCollectorFunc func(context.Context, valuer.UUID) (map[string]any, error)

func (f statsCollectorFunc) Collect(ctx context.Context, orgID valuer.UUID) (map[string]any, error) {
	return f(ctx, orgID)
}

type recordingHandler struct {
	mutex   *sync.Mutex
	records *[]slog.Record
	attrs   []slog.Attr
}

func newRecordingHandler(records *[]slog.Record) *recordingHandler {
	return &recordingHandler{mutex: &sync.Mutex{}, records: records}
}

func (h *recordingHandler) Enabled(context.Context, slog.Level) bool {
	return true
}

func (h *recordingHandler) Handle(_ context.Context, record slog.Record) error {
	record.AddAttrs(h.attrs...)
	h.mutex.Lock()
	defer h.mutex.Unlock()
	*h.records = append(*h.records, record.Clone())
	return nil
}

func (h *recordingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &recordingHandler{
		mutex:   h.mutex,
		records: h.records,
		attrs:   append(h.attrs, attrs...),
	}
}

func (h *recordingHandler) WithGroup(string) slog.Handler {
	return h
}
