package panels

import (
	"context"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

type nopPanel struct{ d bus.Descriptor }

func (p nopPanel) Descriptor() bus.Descriptor { return p.d }
func (p nopPanel) Run(ctx context.Context, _ bus.Port) error {
	<-ctx.Done()
	return nil
}

func TestRegistry(t *testing.T) {
	Register(Info{Type: "test.panel", Title: "Test", User: true, New: func(cfg Config) (bus.Panel, error) {
		return nopPanel{bus.NewDescriptor("test.panel", bus.KindSoftware)}, nil
	}})
	p, err := New("test.panel", Config{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Descriptor().Type != "test.panel" {
		t.Fatal("wrong panel")
	}
	if _, err := New("nope", Config{}); err != ErrUnknown {
		t.Fatalf("err = %v", err)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate registration did not panic")
		}
	}()
	Register(Info{Type: "test.panel"})
}

var _ = labels.TypeByName
