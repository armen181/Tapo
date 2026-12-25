package main

import (
	"encoding/json"
	"fmt"
	"text/tabwriter"
)

func (a *app) list(args []string) error {
	fs := a.flags("list")
	all := fs.Bool("all", false, "include devices that are not cameras")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := parse(fs, args); err != nil {
		return err
	}
	ctx, cancel := signalContext()
	defer cancel()
	acc, err := a.signedIn(ctx, false)
	if err != nil {
		return err
	}
	defer acc.Close()
	devices := acc.Devices()
	if !*all {
		devices = cameras(devices)
	}
	if *asJSON {
		enc := json.NewEncoder(a.out)
		enc.SetIndent("", "  ")
		return enc.Encode(devices)
	}
	tw := tabwriter.NewWriter(a.out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tMODEL\tSTATUS\tSLUG\tID")
	for _, d := range devices {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\n", d.Name(), d.Model, d.Status, d.Slug(), d.DeviceID)
	}
	return tw.Flush()
}
