package mqtt

import "testing"

func TestParseTopic(t *testing.T) {
	cases := []struct {
		name     string
		root     string
		topic    string
		site     string
		machine  string
		kind     string
		wantOkay bool
	}{
		{
			name:     "valid telemetry",
			root:     "factory/fasyaais-demo9a3f",
			topic:    "factory/fasyaais-demo9a3f/plant-a/press-01/telemetry",
			site:     "plant-a",
			machine:  "press-01",
			kind:     "telemetry",
			wantOkay: true,
		},
		{
			name:     "valid ack with trailing root slash",
			root:     "factory/demo/",
			topic:    "factory/demo/site-x/machine-7/ack",
			site:     "site-x",
			machine:  "machine-7",
			kind:     "ack",
			wantOkay: true,
		},
		{
			name:     "wrong root",
			root:     "factory/demo",
			topic:    "other/demo/plant-a/press-01/telemetry",
			wantOkay: false,
		},
		{
			name:     "missing segment",
			root:     "factory/demo",
			topic:    "factory/demo/plant-a/telemetry",
			wantOkay: false,
		},
		{
			name:     "extra segment",
			root:     "factory/demo",
			topic:    "factory/demo/plant-a/press-01/telemetry/extra",
			wantOkay: false,
		},
		{
			name:     "empty machine segment",
			root:     "factory/demo",
			topic:    "factory/demo/plant-a//telemetry",
			wantOkay: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			site, machine, kind, ok := ParseTopic(tc.root, tc.topic)
			if ok != tc.wantOkay {
				t.Fatalf("ParseTopic() ok = %v, want %v", ok, tc.wantOkay)
			}
			if !ok {
				return
			}
			if site != tc.site || machine != tc.machine || kind != tc.kind {
				t.Fatalf("ParseTopic() = (%q, %q, %q), want (%q, %q, %q)",
					site, machine, kind, tc.site, tc.machine, tc.kind)
			}
		})
	}
}
