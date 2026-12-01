package cmd

import (
	"fmt"
	"os"
	"strings"

	"charm.land/glamour/v2"
	"github.com/charmbracelet/x/term"
	"github.com/qlik-oss/gopherciser/generatedocs/generated"
	"github.com/qlik-oss/gopherciser/generatedocs/pkg/common"
	"github.com/spf13/cobra"
)

type helpKind struct {
	title string
	docs  map[string]common.DocEntry
}

func helpKinds() []helpKind {
	d := generated.Docs()
	return []helpKind{{"Actions", d.Actions}, {"Config sections", d.Config}, {"Schedulers", d.Schedulers}}
}

func helpLong() string {
	var b strings.Builder
	b.WriteString("Print markdown help for an action, a config section or a scheduler type.\n")
	for _, k := range helpKinds() {
		fmt.Fprintf(&b, "\n%s:\n  %s\n", k.title, strings.Join(common.Keys(k.docs), ", "))
	}
	return strings.TrimRight(b.String(), "\n")
}

var helpMarkdown bool

func init() {
	helpCmd.Flags().BoolVar(&helpMarkdown, "markdown", false, "print unrendered markdown.")
	helpCmd.SetHelpFunc(func(c *cobra.Command, args []string) {
		c.Long = helpLong()
		RootCmd.HelpFunc()(c, args)
	})
	RootCmd.AddCommand(helpCmd)
}

var helpCmd = &cobra.Command{
	Use:   "help [name]",
	Short: "print help for an action, config section or scheduler",
	Example: `  gopherciser help
  gopherciser help openapp
  gopherciser help --markdown openapp
  gopherciser help settings
  gopherciser help simple`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			cmd.Long = helpLong()
			return cmd.Help()
		}
		for _, k := range helpKinds() {
			if text, ok := generated.Help(k.docs, args[0], ""); ok {
				if !helpMarkdown && term.IsTerminal(os.Stdout.Fd()) {
					if r, err := glamour.NewTermRenderer(glamour.WithStandardStyle("dark"), glamour.WithWordWrap(80)); err == nil {
						if out, err := r.Render(text); err == nil {
							text = out
						}
					}
				}
				fmt.Println(text)
				return nil
			}
		}
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		return fmt.Errorf("no help available for %s", args[0])
	},
}
