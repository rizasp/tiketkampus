// Package observe membuat aplikasi yang berjalan dapat ditanya: trace,
// metrik, dan log yang saling merujuk (Bab 22).
package observe

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("tiketkampus")

// Tracing menyiapkan pengiriman trace ke url (OTLP lewat HTTP). Bagian
// ratio dari semua request disimpan utuh. Tanpa url tidak ada yang
// dikirim, tetapi setiap request tetap mendapat trace ID untuk log.
// Fungsi yang dikembalikan mengirim sisa antrean sebelum program mati.
func Tracing(ctx context.Context, service, version, url string,
	ratio float64) (func(context.Context) error, error) {
	opts := []sdk.TracerProviderOption{
		sdk.WithSampler(sdk.ParentBased(sdk.TraceIDRatioBased(ratio))),
		sdk.WithResource(resource.NewSchemaless(
			attribute.String("service.name", service),
			attribute.String("service.version", version))),
	}
	if url == "" {
		opts[0] = sdk.WithSampler(sdk.NeverSample())
	} else {
		out, err := otlptracehttp.New(ctx,
			otlptracehttp.WithEndpointURL(url))
		if err != nil {
			return nil, err
		}
		// Dikirim berkelompok di latar. Bila penerimanya mati, span
		// dibuang; request pengguna tidak pernah menunggunya.
		opts = append(opts, sdk.WithBatcher(out))
	}
	p := sdk.NewTracerProvider(opts...)
	otel.SetTracerProvider(p)
	return p.Shutdown, nil
}

// Start membuka satu span di bawah span yang ada di ctx.
func Start(ctx context.Context, name string,
	opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	return tracer.Start(ctx, name, opts...)
}

// End menutup span dan menandainya gagal bila err tidak nil.
func End(span trace.Span, err error) {
	if err != nil {
		span.SetStatus(codes.Error, "")
		span.RecordError(err)
	}
	span.End()
}

// TraceID adalah nomor yang sama di log, di trace, dan di header
// X-Request-Id; kosong di luar request.
func TraceID(ctx context.Context) string {
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		return sc.TraceID().String()
	}
	return ""
}

var w3c = propagation.TraceContext{}

// Carry menuliskan posisi trace sebagai teks (header traceparent dari
// W3C), supaya dapat dititipkan di outbox dan di header pesan.
func Carry(ctx context.Context) string {
	m := propagation.MapCarrier{}
	w3c.Inject(ctx, m)
	return m["traceparent"]
}

// Resume melanjutkan trace yang dititipkan Carry.
func Resume(ctx context.Context, parent string) context.Context {
	return w3c.Extract(ctx, propagation.MapCarrier{"traceparent": parent})
}
