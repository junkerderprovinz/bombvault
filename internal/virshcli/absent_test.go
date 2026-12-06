package virshcli_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/virshcli"
)

func TestEveryCallOnAbsentLibvirtSaysThereIsNone(t *testing.T) {
	var vc virshcli.Virsh = virshcli.Absent{}
	v := reflect.ValueOf(vc)
	errType := reflect.TypeFor[error]()
	for i := range v.NumMethod() {
		m := v.Type().Method(i)
		fn := v.Method(i)
		args := make([]reflect.Value, fn.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(fn.Type().In(j))
		}
		out := fn.Call(args)
		last := out[len(out)-1]
		if last.Type() != errType {
			continue
		}
		if err, _ := last.Interface().(error); !errors.Is(err, virshcli.ErrNoLibvirt) {
			t.Errorf("%s returned %v, want ErrNoLibvirt", m.Name, err)
		}
	}
	if vc.GuestAgentPing(context.Background(), "vm") {
		t.Error("a guest agent answered where there is no libvirt")
	}
}
