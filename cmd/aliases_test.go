//nolint:revive // package comment not required
package cmd

import (
	"testing"

	"github.com/spf13/cobra"
)

func TestCommandsHaveNoAliases(t *testing.T) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if len(c.Aliases) > 0 {
			t.Errorf("command %q must not define CLI aliases, found: %v", c.CommandPath(), c.Aliases)
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(RootCmd)
}
