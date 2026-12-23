// Command mise tracks beef stock, espagnole, demi-glace, chicken stock and
// mirepoix vegetables, and says which batch to make next.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/andy-trimble/mise/inventory"
	"github.com/andy-trimble/mise/inventory/sqlite"
	"github.com/andy-trimble/mise/logging"
)

const usage = `usage: mise [--db PATH] [--no-color] <command> [args]

  status                          what's on hand, what to make next
  shopping                        vegetables and herbs to buy for everything on the make-next list
  made <product> [--yield N]      record a batch (adds yield, deducts inputs)
  cooked <recipe>                 record cooking a recipe (deducts its uses)
  set <item> <amount>             correct a count
  add <item> <amount>             add to a count (negative = used)
  have <herb> | out <herb>        bought a bunch / used it up
  recipe add <name> --stock beef|chicken [--cups 2] [--demi 1]
  recipe list | recipe remove <name>
  batch list | batch show <product>
  batch set <product> --yield N --input onion=2 --input carrot=2 ...
  min <item> <amount>             set a minimum
  log [-n 20]                     recent changes
  undo                            reverse the most recent change
  serve [--addr HOST:PORT]        web app (default 127.0.0.1:8080, or $MISE_ADDR)

Products: beef, espagnole, demi, chicken. Vegetables: onion, carrot, celery.
Herbs: parsley, thyme.
Database: --db, else $MISE_DB, else ~/.local/share/mise/mise.db
Color: on in a terminal; off with --no-color, NO_COLOR, or when piped.
`

// version is set when a release image is built (see the Dockerfile).
var version = "dev"

// env is what each command gets.
type env struct {
	ctx    context.Context
	svc    *inventory.Service
	stdout io.Writer
	stderr io.Writer
	paint  painter
	getenv func(string) string
	dbPath string

	// For serve, which logs instead of printing; log is nil for other commands.
	log                  *slog.Logger
	schemaFrom, schemaTo int
}

type command func(e *env, args []string) error

var commands = map[string]command{
	"status":   cmdStatus,
	"shopping": cmdShopping,
	"have":     cmdHave,
	"out":      cmdOut,
	"made":     cmdMade,
	"cooked":   cmdCooked,
	"set":      cmdSet,
	"add":      cmdAdd,
	"undo":     cmdUndo,
	"log":      cmdLog,
	"min":      cmdMin,
	"batch":    cmdBatch,
	"recipe":   cmdRecipe,
	"serve":    cmdServe,
}

// errUsage marks bad command-line usage (exit 2).
var errUsage = errors.New("usage")

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}

func run(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	return runContext(context.Background(), args, stdout, stderr, getenv)
}

// runContext is run with a context; cancelling it stops a long-running
// command (serve) cleanly.
func runContext(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet("mise", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dbFlag := fs.String("db", "", "database path")
	noColor := fs.Bool("no-color", false, "disable color")
	if err := fs.Parse(args); err != nil {
		fmt.Fprint(stderr, usage)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 || rest[0] == "help" || rest[0] == "-h" || rest[0] == "--help" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	cmd, ok := commands[rest[0]]
	if !ok {
		fmt.Fprintf(stderr, "mise: unknown command %q\n\n%s", rest[0], usage)
		return 2
	}
	var logger *slog.Logger
	if rest[0] == "serve" {
		logger = logging.New(stdout, isTerminal(stdout), getenv)
	}
	// fail reports why the command can't go on: in serve's log, or on stderr.
	fail := func(err error, text string) int {
		if logger != nil {
			logger.Error("serve failed", "error", err)
		} else {
			fmt.Fprintf(stderr, "mise: %s\n", text)
		}
		return 1
	}
	path, err := dbPath(*dbFlag, getenv)
	if err != nil {
		return fail(err, err.Error())
	}
	st, err := sqlite.Open(path)
	if err != nil {
		err = fmt.Errorf("opening %s: %w", path, err)
		return fail(err, err.Error())
	}
	defer st.Close()
	e := &env{ctx: ctx, svc: &inventory.Service{Store: st}, stdout: stdout, stderr: stderr,
		paint: painter{colorEnabled(stdout, *noColor, getenv)}, getenv: getenv, dbPath: path, log: logger}
	e.schemaFrom, e.schemaTo = st.SchemaVersions()
	if err := cmd(e, rest[1:]); err != nil {
		if errors.Is(err, errUsage) {
			fmt.Fprintf(stderr, "mise: %s (run 'mise help' for usage)\n", strings.TrimPrefix(err.Error(), "usage: "))
			return 2
		}
		return fail(err, errText(err))
	}
	return 0
}

// errText drops the sentinel prefix ("not found: ", "invalid: ") from domain errors.
func errText(err error) string {
	s := err.Error()
	for _, p := range []string{inventory.ErrNotFound.Error() + ": ", inventory.ErrInvalid.Error() + ": "} {
		s = strings.TrimPrefix(s, p)
	}
	return s
}

func usageErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", errUsage, fmt.Sprintf(format, a...))
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parse parses fs over args and requires exactly n positional args.
func parse(fs *flag.FlagSet, args []string, n int, what string) ([]string, error) {
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return nil, usageErr("%s: %v", fs.Name(), err)
	}
	if len(pos) != n {
		return nil, usageErr("%s needs %s", fs.Name(), what)
	}
	return pos, nil
}

// units maps item name to unit, for formatting.
func (e *env) units() (map[string]string, error) {
	st, err := e.svc.Status(e.ctx)
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, it := range st.Items {
		m[it.Name] = it.Unit
	}
	return m, nil
}

func qtyText(q inventory.Qty, units map[string]string) string {
	return inventory.FormatQty(q, units[q.Item])
}

func qtyList(qs []inventory.Qty, units map[string]string) string {
	parts := make([]string, len(qs))
	for i, q := range qs {
		parts[i] = qtyText(q, units)
	}
	return strings.Join(parts, ", ")
}
