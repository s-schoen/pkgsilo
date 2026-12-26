package service

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const (
	// meterName is the instrumentation scope of the package metrics.
	meterName = "pkgsilo/feature/package"
	// uploadsName counts the uploads by format and outcome, and uploadSizeName records the sizes of the uploads
	// received. semconv has no package metrics, so they're pkgsilo's own.
	uploadsName    = "pkgsilo.package.uploads"
	uploadSizeName = "pkgsilo.package.upload.size"

	formatKey  = attribute.Key("pkgsilo.package.format")
	outcomeKey = attribute.Key("pkgsilo.package.outcome")
)

// outcome is the outcome of an upload: the value of the attribute pkgsilo.package.outcome.
type outcome string

const (
	// outcomeCreated is an upload that stored a new package.
	outcomeCreated outcome = "created"
	// outcomeExisting is an upload of the same bytes as a package that the repository has.
	outcomeExisting outcome = "existing"
	// outcomeInvalid is an upload that isn't a package of the repository's format, or is too large.
	outcomeInvalid outcome = "invalid"
	// outcomeConflict is an upload of other bytes than the package with its name, version and architecture, or of a
	// version that one of its distributions wouldn't keep.
	outcomeConflict outcome = "conflict"
	// outcomeDenied is an upload that the policies don't allow.
	outcomeDenied outcome = "denied"
)

// uploadSizeBuckets are the boundaries of the buckets of upload sizes, in bytes: powers of 4 from 1 KiB to
// 1 GiB, the default of the largest package.
var uploadSizeBuckets = []float64{
	1 << 10, 1 << 12, 1 << 14, 1 << 16, 1 << 18, 1 << 20, 1 << 22, 1 << 24,
	1 << 26, 1 << 28, 1 << 30,
}

// uploadMetrics records pkgsilo.package.uploads, with the attributes pkgsilo.package.format and
// pkgsilo.package.outcome, and pkgsilo.package.upload.size, with pkgsilo.package.format, of every upload whose body
// was received. Uploads that fail before an outcome, such as to a missing repository, aren't counted: the HTTP
// metrics count them.
type uploadMetrics struct {
	uploads metric.Int64Counter
	sizes   metric.Int64Histogram
}

// newUploadMetrics creates the instruments with provider. It panics if an instrument can't be created, which only
// a bug in its definition can cause.
func newUploadMetrics(provider metric.MeterProvider) uploadMetrics {
	meter := provider.Meter(meterName)
	uploads, err := meter.Int64Counter(uploadsName, metric.WithUnit("{upload}"),
		metric.WithDescription("The number of package uploads, by format and outcome."))
	if err != nil {
		panic(fmt.Sprintf("package: create %s: %v", uploadsName, err))
	}
	sizes, err := meter.Int64Histogram(uploadSizeName, metric.WithUnit("By"),
		metric.WithDescription("The sizes of the package uploads received, by format."),
		metric.WithExplicitBucketBoundaries(uploadSizeBuckets...))
	if err != nil {
		panic(fmt.Sprintf("package: create %s: %v", uploadSizeName, err))
	}

	return uploadMetrics{uploads: uploads, sizes: sizes}
}

func (m uploadMetrics) recordOutcome(ctx context.Context, format string, o outcome) {
	m.uploads.Add(ctx, 1, metric.WithAttributes(formatKey.String(format), outcomeKey.String(string(o))))
}

func (m uploadMetrics) recordSize(ctx context.Context, format string, size int64) {
	m.sizes.Record(ctx, size, metric.WithAttributes(formatKey.String(format)))
}
