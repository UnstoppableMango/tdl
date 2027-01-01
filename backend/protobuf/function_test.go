package protobuf_test

import (
	"testing"

	"github.com/unstoppablemango/tdl/plugin"
)

func TestSingleMessageParameterIsTheRequest(t *testing.T) {
	const src = `package acme.widgets.v1

type GetWidgetRequest { name: string }

type Widget { name: string }

type WidgetService {
  GetWidget(req: GetWidgetRequest) -> Widget
  Describe: (Widget) -> Widget
}

target protobuf for acme.widgets.v1 {
  WidgetService => service
}
`
	resp := generateIR(t, lower(t, "widgets.tdl", src, nil))
	if len(uncoded(resp.GetDiagnostics())) != 0 {
		t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
	}
	out := compile(t, resp)
	contains(t, out,
		"rpc GetWidget(GetWidgetRequest) returns (Widget);",
		"rpc Describe(Widget) returns (Widget);",
	)
	absent(t, out, "GetWidgetRequestRequest", "DescribeRequest")
}

// The synthesized message is named after the rpc and numbered in
// parameter order; a lone scalar parameter is wrapped too.
func TestOtherParameterListsSynthesizeARequest(t *testing.T) {
	const src = `package acme.widgets.v1

type Widget { name: string }

type WidgetService {
  ListWidgets(parent: string, pageSize: int32) -> Widget
  GetWidget(name: string) -> Widget
  Latest() -> Widget
}

target protobuf for acme.widgets.v1 {
  WidgetService => service
}
`
	resp := generateIR(t, lower(t, "widgets.tdl", src, nil))
	if len(uncoded(resp.GetDiagnostics())) != 0 {
		t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
	}
	contains(t, compile(t, resp),
		"message ListWidgetsRequest { string parent = 1; int32 page_size = 2; }",
		"message GetWidgetRequest { string name = 1; }",
		"message LatestRequest {}",
		"rpc ListWidgets(ListWidgetsRequest) returns (Widget);",
		"rpc GetWidget(GetWidgetRequest) returns (Widget);",
		"rpc Latest(LatestRequest) returns (Widget);",
	)
}

func TestNoResultIsEmpty(t *testing.T) {
	const src = `package acme.widgets.v1

type Widget { name: string }

type WidgetService {
  Delete(w: Widget)
  Touch: (Widget) -> ()
}

target protobuf for acme.widgets.v1 {
  WidgetService => service
}
`
	resp := generateIR(t, lower(t, "widgets.tdl", src, nil))
	if len(uncoded(resp.GetDiagnostics())) != 0 {
		t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
	}
	contains(t, compile(t, resp),
		`import "google/protobuf/empty.proto";`,
		"rpc Delete(Widget) returns (google.protobuf.Empty);",
		"rpc Touch(Widget) returns (google.protobuf.Empty);",
	)
}

// The prelude's Stream needs no tag.
func TestPreludeStreamIsStreamed(t *testing.T) {
	const src = `package acme.widgets.v1

type WatchRequest { name: string }

type Widget { name: string }

type Chunk { data: string }

type WidgetService {
  Watch(req: WatchRequest) -> Stream<Widget>
  Upload(chunks: Stream<Chunk>) -> Widget
  Chat: (Stream<Chunk>) -> Stream<Widget>
}

target protobuf for acme.widgets.v1 {
  WidgetService => service
}
`
	resp := generateIR(t, lower(t, "widgets.tdl", src, nil))
	if len(uncoded(resp.GetDiagnostics())) != 0 {
		t.Errorf("diagnostics = %+v", uncoded(resp.GetDiagnostics()))
	}
	contains(t, compile(t, resp),
		"rpc Watch(WatchRequest) returns (stream Widget);",
		"rpc Upload(stream Chunk) returns (Widget);",
		"rpc Chat(stream Chunk) returns (stream Widget);",
	)
}

// The field is dropped and the message is still generated.
func TestFunctionFieldOutsideAServiceIsSkipped(t *testing.T) {
	const src = `package acme.widgets.v1

type Widget {
  name: string
  render: (string) -> string
}
`
	resp := generateIR(t, lower(t, "widgets.tdl", src, nil))
	diags := uncoded(resp.GetDiagnostics())
	var warned bool
	for _, d := range resp.GetDiagnostics() {
		if d.GetSeverity() == plugin.Severity_SEVERITY_WARNING && d.GetPosition().GetLine() == 5 {
			warned = true
			contains(t, d.GetMessage(), "Widget.render", "service")
		}
	}
	if !warned || len(diags) != 0 {
		t.Errorf("diagnostics = %+v, want one coded warning at line 5", resp.GetDiagnostics())
	}
	out := compile(t, resp)
	contains(t, out, "message Widget { string name = 1; }")
	absent(t, out, "render")
}
