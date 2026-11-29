package control

import (
	"expvar"
	"fmt"
	"testing"
	"time"
)

func TestExpvarIntReadsSupportedMetricsAndDefaults(t *testing.T) {
	name := fmt.Sprintf("control_test_expvar_%d", time.Now().UnixNano())
	integer := expvar.NewInt(name + "_int")
	integer.Set(17)
	expvar.Publish(name+"_func_int", expvar.Func(func() any { return int64(23) }))
	expvar.Publish(name+"_func_other", expvar.Func(func() any { return "not an integer" }))
	expvar.NewString(name + "_string").Set("not an integer metric")

	for _, test := range []struct {
		name string
		want int64
	}{
		{name: name + "_int", want: 17},
		{name: name + "_func_int", want: 23},
		{name: name + "_func_other", want: 0},
		{name: name + "_string", want: 0},
		{name: name + "_missing", want: 0},
	} {
		if got := expvarInt(test.name); got != test.want {
			t.Errorf("expvarInt(%q)=%d, want %d", test.name, got, test.want)
		}
	}
}
