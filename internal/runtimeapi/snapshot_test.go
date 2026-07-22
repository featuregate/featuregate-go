package runtimeapi

import (
	"errors"
	"os"
	"testing"

	"github.com/featuregate/featuregate-go/internal/evaluation"
)

func TestDecodeRuntimeSnapshot(t *testing.T) {
	body, err := os.ReadFile("testdata/snapshot.json")

	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	snapshot, err := decodeRuntimeSnapshot(body)

	if err != nil {
		t.Fatalf("decodeRuntimeSnapshot() error = %v", err)
	}

	if snapshot.version != "version-1" {
		t.Fatalf("version = %q", snapshot.version)
	}

	checkout := snapshot.engine.Resolve("checkout", evaluation.Context{
		TargetingKey: "customer-123",
		Attributes:   map[string]any{"country": "AU"},
	})

	if checkout.Value != true || checkout.Reason != evaluation.ReasonTargetingMatch {
		t.Fatalf("checkout result = %#v", checkout)
	}

	theme := snapshot.engine.Resolve("theme", evaluation.Context{})

	if theme.Reason != evaluation.ReasonEnvironmentDefault {
		t.Fatalf("theme result = %#v", theme)
	}

	themeValue, ok := theme.Value.(map[string]any)

	if !ok || themeValue["contrast"] != 1.5 {
		t.Fatalf("theme value = %#v", theme.Value)
	}
}

func TestDecodeRuntimeSnapshotSortsRules(t *testing.T) {
	body := []byte(`{"snapshot":{"version":"v","flags":[{
      "key":"x","type":"boolean","killSwitch":{"active":false},"defaultValue":false,
      "rules":[
        {"sortOrder":2,"conditionsMatch":"all","serveValue":false,"conditions":[
          {"type":"attribute_match","sortOrder":1,"attributePath":"country","operator":"equals","value":"AU","rolloutPercentage":null}
        ]},
        {"sortOrder":1,"conditionsMatch":"all","serveValue":true,"conditions":[
          {"type":"attribute_match","sortOrder":1,"attributePath":"country","operator":"equals","value":"AU","rolloutPercentage":null}
        ]}
      ]
    }]}}`)

	snapshot, err := decodeRuntimeSnapshot(body)

	if err != nil {
		t.Fatalf("decodeRuntimeSnapshot() error = %v", err)
	}

	result := snapshot.engine.Resolve("x", evaluation.Context{Attributes: map[string]any{"country": "AU"}})

	if result.Value != true || result.Reason != evaluation.ReasonTargetingMatch {
		t.Fatalf("result = %#v", result)
	}
}

func TestDecodeRuntimeSnapshotRejectsInvalidData(t *testing.T) {
	tests := []struct {
		name string
		body string
		path string
	}{
		{"invalid JSON", `{`, "response"},
		{"missing snapshot", `{}`, "response.snapshot"},
		{"empty version", `{"snapshot":{"version":"","flags":[]}}`, "snapshot.version"},
		{"duplicate key", `{"snapshot":{"version":"v","flags":[{"key":"x","type":"boolean","killSwitch":{"active":false},"defaultValue":true,"rules":[]},{"key":"x","type":"boolean","killSwitch":{"active":false},"defaultValue":false,"rules":[]}]}}`, "snapshot.flags[1].key"},
		{"wrong flag type", `{"snapshot":{"version":"v","flags":[{"key":"x","type":"boolean","killSwitch":{"active":false},"defaultValue":"yes","rules":[]}]}}`, "snapshot.flags[0].defaultValue"},
		{"unsafe integer", `{"snapshot":{"version":"v","flags":[{"key":"x","type":"number","killSwitch":{"active":false},"defaultValue":9007199254740992,"rules":[]}]}}`, "snapshot.flags[0].defaultValue"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := decodeRuntimeSnapshot([]byte(test.body))

			var apiError *Error

			if !errors.As(err, &apiError) || apiError.Kind != ErrorSnapshot || apiError.Path != test.path {
				t.Fatalf("error = %#v, want snapshot error at %q", err, test.path)
			}
		})
	}
}

func TestDecodeRuntimeSnapshotPrunesIncompleteConditions(t *testing.T) {
	body := []byte(`{
      "snapshot": {"version":"v", "flags":[{
        "key":"x", "type":"boolean", "killSwitch":{"active":false}, "defaultValue":false,
        "rules":[
          {"sortOrder":1,"conditionsMatch":"all","serveValue":true,"conditions":[
            {"type":"attribute_match","sortOrder":1,"attributePath":null,"operator":"equals","value":"x","rolloutPercentage":null}
          ]},
          {"sortOrder":2,"conditionsMatch":"any","serveValue":true,"conditions":[
            {"type":"attribute_match","sortOrder":1,"attributePath":null,"operator":"equals","value":"x","rolloutPercentage":null},
            {"type":"attribute_match","sortOrder":2,"attributePath":"country","operator":"equals","value":"AU","rolloutPercentage":null}
          ]}
        ]
      }]}
    }`)

	snapshot, err := decodeRuntimeSnapshot(body)

	if err != nil {
		t.Fatalf("decodeRuntimeSnapshot() error = %v", err)
	}

	result := snapshot.engine.Resolve("x", evaluation.Context{Attributes: map[string]any{"country": "AU"}})

	if result.Value != true || result.Reason != evaluation.ReasonTargetingMatch {
		t.Fatalf("result = %#v", result)
	}
}

func FuzzDecodeRuntimeSnapshot(f *testing.F) {
	f.Add([]byte(`{"snapshot":{"version":"version-1","flags":[]}}`))
	f.Add([]byte(`{"snapshot":{"version":"v","flags":[]}}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`not-json`))

	f.Fuzz(func(t *testing.T, body []byte) {
		_, _ = decodeRuntimeSnapshot(body)
	})
}
