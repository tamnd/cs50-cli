package cli

import (
	"github.com/spf13/cobra"
	"github.com/tamnd/cs50-cli/cs50"
)

func (a *App) searchCmd() *cobra.Command {
	var course, year string

	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search CS50 weeks by topic",
		Long: `Search the CS50 course schedule for weeks whose title or topic
contains the given query (case-insensitive substring match).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if course == "" {
				course = cs50.DefaultCourse
			}
			if year == "" {
				year = cs50.DefaultYear
			}
			query := args[0]
			n := a.effectiveLimit(0)
			a.progressf("searching CS50 %s %s for %q...", course, year, query)
			results, err := a.client.Search(cmd.Context(), query, course, year, n)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(results, len(results))
		},
	}

	cmd.Flags().StringVar(&course, "course", "", "course to search: x, python, sql (default: "+cs50.DefaultCourse+")")
	cmd.Flags().StringVar(&year, "year", "", "course year (default: "+cs50.DefaultYear+")")
	return cmd
}
