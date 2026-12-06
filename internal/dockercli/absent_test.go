package dockercli_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/dockercli"
)

func TestEveryCallOnAbsentDockerSaysThereIsNone(t *testing.T) {
	var d dockercli.Docker = dockercli.Absent{}
	v := reflect.ValueOf(d)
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
		if err, _ := last.Interface().(error); !errors.Is(err, dockercli.ErrNoDocker) {
			t.Errorf("%s returned %v, want ErrNoDocker", m.Name, err)
		}
	}
}
