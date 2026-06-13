package cli

import (
	"github.com/spf13/cobra"
	"github.com/tamnd/cs50-cli/cs50"
)

func (a *App) weeksCmd() *cobra.Command {
	var course, year string

	cmd := &cobra.Command{
		Use:   "weeks",
		Short: "List weeks from the CS50 course schedule",
		Long: `List weeks from the CS50 course schedule page.

By default the CS50x course (x) for year 2024 is used. Pass --course to
select another course (e.g. python, sql) and --year for a different year.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if course == "" {
				course = cs50.DefaultCourse
			}
			if year == "" {
				year = cs50.DefaultYear
			}
			n := a.effectiveLimit(0)
			a.progressf("fetching weeks for CS50 %s %s...", course, year)
			weeks, err := a.client.Weeks(cmd.Context(), course, year, n)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(weeks, len(weeks))
		},
	}

	cmd.Flags().StringVar(&course, "course", "", "course to fetch: x, python, sql (default: "+cs50.DefaultCourse+")")
	cmd.Flags().StringVar(&year, "year", "", "course year (default: "+cs50.DefaultYear+")")
	return cmd
}
