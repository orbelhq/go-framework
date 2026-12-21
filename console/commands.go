package console

import (
	"flag"
	"slices"
	"strings"
)

// commands are the commands of the project, sorted by name.
func commands() []command {
	all := slices.Concat(projectCommands(), codeCommands(), dataCommands())
	slices.SortFunc(all, func(a, b command) int { return strings.Compare(a.name, b.name) })

	return all
}

// projectCommands run, check and describe the project.
func projectCommands() []command {
	return []command{
		{name: "about", description: "Show the versions and settings of the project", run: runAbout},
		{name: "check", description: "Run code style, vet, lint and tests; the work is done when this passes",
			run: runCheck},
		{name: "down", description: "Stop and remove the Docker services of the project (docker compose down)",
			run: compose("down"), raw: true},
		{name: "list", description: "List the commands", run: runList},
		{name: "logs", description: "Show the logs of the Docker services, such as orbel logs -f api",
			run: compose("logs"), raw: true},
		{name: "mcp", description: "Start the development MCP server on stdio, for the AI agents of the project",
			run: runMCP},
		{name: "routes", description: "List the routes by version, with their rules and handler", run: runRoutes},
		{name: "serve", description: "Serve the API on http://127.0.0.1:8000 (HOST, PORT)", run: runServe},
		{name: "up", description: "Start the API and its services with Docker (docker compose up)",
			run: compose("up"), raw: true},
	}
}

// codeCommands write code and documents of the project.
func codeCommands() []command {
	return []command{
		{name: "ai install", description: "Copy the skills of .ai/skills to .claude/skills and .agents/skills",
			run: runAIInstall},
		{name: "make api", description: "Create the domains and routes of an OpenAPI document: make api openapi.json",
			run: runMakeAPI},
		{name: "make resource", description: "Create a domain in internal/: make resource Product name:string",
			run: runMakeResource},
		{name: "openapi", description: "Print the OpenAPI 3.1 document of the routes, or write it with -output=file",
			run: runOpenAPI, flags: outputFlag},
		{name: "version deprecate", description: "Deprecate an API version: version deprecate -sunset=2027-07-01 1",
			run: runVersionDeprecate, flags: sunsetFlag},
		{name: "version new", description: "Start the next API version: copy the last routes/vN.go to routes/vN+1.go",
			run: runVersionNew},
	}
}

// dataCommands change the database, the tables and the cache.
func dataCommands() []command {
	return []command{
		{name: "cache clear", description: "Delete every entry of the cache (storage/cache)", run: runCacheClear},
		{name: "db seed", description: "Fill the tables with the rows of the seeds of app.Seeds(...)", run: runSeed},
		{name: "make migration", description: "Create the next migration of database/migrations: make migration create_posts",
			run: runMakeMigration},
		{name: "migrate", description: "Apply the migrations of database/migrations not applied yet", run: runMigrate},
		{name: "migrate status", description: "List the migrations, with when each was applied", run: runMigrateStatus},
	}
}

func outputFlag(flags *flag.FlagSet, c *cli) {
	flags.StringVar(&c.output, "output", "", "write the document to this file")
}

func sunsetFlag(flags *flag.FlagSet, c *cli) {
	flags.StringVar(&c.until, "sunset", "", "the date the version stops answering, YYYY-MM-DD")
}
