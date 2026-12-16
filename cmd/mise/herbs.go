package main

import "github.com/andy-trimble/mise/inventory"

func herbCmd(name string, fn func(e *env, herb string) (inventory.Result, error)) command {
	return func(e *env, args []string) error {
		pos, err := parse(newFlags(name), args, 1, "an herb (parsley or thyme)")
		if err != nil {
			return err
		}
		r, err := fn(e, pos[0])
		if err != nil {
			return err
		}
		return printResult(e, r)
	}
}

var cmdHave = herbCmd("have", func(e *env, herb string) (inventory.Result, error) {
	return e.svc.Have(e.ctx, herb)
})

var cmdOut = herbCmd("out", func(e *env, herb string) (inventory.Result, error) {
	return e.svc.Out(e.ctx, herb)
})
