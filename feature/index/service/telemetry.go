package service

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

const (
	// scopeName is the instrumentation scope of the index metrics and spans. semconv has neither for package
	// indexes, so they're pkgsilo's own.
	scopeName = "pkgsilo/feature/index"
	// buildSpanName is the span of a build of a distribution's index, under which the parsing, the signing and the
	// blob writes nest.
	buildSpanName = "pkgsilo.index.build"
	// buildsName counts the builds by format and outcome, and buildDurationName records how long they took.
	buildsName        = "pkgsilo.index.builds"
	buildDurationName = "pkgsilo.index.build.duration"

	formatKey  = attribute.Key("pkgsilo.index.format")
	outcomeKey = attribute.Key("pkgsilo.index.outcome")
	// repositoryIDKey and distributionKey name the distribution built, and packagesKey counts the packages that
	// its index lists: the span's attributes beyond the format.
	repositoryIDKey = attribute.Key("pkgsilo.index.repository_id")
	distributionKey = attribute.Key("pkgsilo.index.distribution")
	packagesKey     = attribute.Key("pkgsilo.index.packages")
)

// outcome is the outcome of a build: the value of the attribute pkgsilo.index.outcome.
type outcome string

const (
	// outcomeBuilt is a build that stored a new version, which its transaction may still roll back.
	outcomeBuilt outcome = "built"
	// outcomeFailed is a build that failed, such as for an expired signing key.
	outcomeFailed outcome = "failed"
)

// buildDurationBuckets are the boundaries of the buckets of build durations, in seconds: a build parses every
// published package again, so a large distribution takes seconds.
var buildDurationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60}

// buildMetrics records pkgsilo.index.builds and pkgsilo.index.build.duration, with the attributes
// pkgsilo.index.format and pkgsilo.index.outcome, of every build.
type buildMetrics struct {
	builds    metric.Int64Counter
	durations metric.Float64Histogram
}

// newBuildMetrics creates the instruments with provider. It panics if an instrument can't be created, which only a
// bug in its definition can cause.
func newBuildMetrics(provider metric.MeterProvider) buildMetrics {
	meter := provider.Meter(scopeName)
	builds, err := meter.Int64Counter(buildsName, metric.WithUnit("{build}"),
		metric.WithDescription("The number of builds of distribution indexes, by format and outcome."))
	if err != nil {
		panic(fmt.Sprintf("index: create %s: %v", buildsName, err))
	}
	durations, err := meter.Float64Histogram(buildDurationName, metric.WithUnit("s"),
		metric.WithDescription("The durations of the builds of distribution indexes, by format and outcome."),
		metric.WithExplicitBucketBoundaries(buildDurationBuckets...))
	if err != nil {
		panic(fmt.Sprintf("index: create %s: %v", buildDurationName, err))
	}

	return buildMetrics{builds: builds, durations: durations}
}

func (m buildMetrics) record(ctx context.Context, format string, o outcome, duration time.Duration) {
	attrs := metric.WithAttributes(formatKey.String(format), outcomeKey.String(string(o)))
	m.builds.Add(ctx, 1, attrs)
	m.durations.Record(ctx, duration.Seconds(), attrs)
}

// newTracer returns the tracer of the build spans from provider.
func newTracer(provider trace.TracerProvider) trace.Tracer {
	return provider.Tracer(scopeName)
}
