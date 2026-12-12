// check-coverage is a maintainer-only evidence report, not a shipped CLI surface.
package main

import (
	"flag"
	"fmt"
	"os"

	"faultline/internal/coverage"
)

func main() {
	src := flag.String("playbooks", "playbooks/bundled", "resolved playbook directory")
	fixtures := flag.String("fixtures", "fixtures", "accepted fixture corpus")
	jsonOut := flag.Bool("json", false, "print JSON")
	check := flag.Bool("check", false, "fail when a log playbook has no positive fixture")
	flag.Parse()
	report, err := coverage.Build(coverage.Options{PlaybookDir: *src, FixtureRoot: *fixtures})
	if err == nil {
		if *jsonOut {
			err = coverage.WriteJSON(os.Stdout, report)
		} else {
			err = coverage.WriteText(os.Stdout, report)
		}
	}
	if err == nil && *check && len(report.MissingFixtures) > 0 {
		err = fmt.Errorf("%d playbooks have no positive fixture", len(report.MissingFixtures))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
