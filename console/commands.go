package console

import (
	"flag"
	"slices"
	"strings"
	"sync"
)

// commandTable holds the commands of the project, built at the first use: a variable initialised with them would
// refer to itself through runList.
var commandTable struct {
	once     sync.Once
	commands []command
}

// commands are the commands of the project, sorted by name, with their words split once.
func commands() []command {
	commandTable.once.Do(func() { commandTable.commands = allCommands() })

	return commandTable.commands
}

// allCommands are the commands of the project, sorted by name, with their words split.
func allCommands() []command {
	all := slices.Concat(projectCommands(), codeCommands(), storageCommands())

	for i := range all {
		all[i].words = strings.Fields(all[i].name)
	}

	slices.SortFunc(all, func(a, b command) int { return strings.Compare(a.name, b.name) })

	return all
}

// projectCommands run, check and describe the project.
func projectCommands() []command {
	return []command{
		{name: "about", description: "Show the versions and settings of the project", run: runAbout, needsApp: true},
		{name: "check", description: "Run style, vet, lint, strict rules and tests; the work is done when this passes",
			run: runCheck, tool: true},
		{name: "down", description: "Stop and remove the Docker services of the project (docker compose down)",
			run: runDown},
		{name: "list", description: "List the commands", run: runList},
		{name: "logs", description: "Follow the logs of the Docker services (docker compose logs --follow)",
			run: runLogs},
		{name: "mcp", description: "Start the development MCP server on stdio, for the AI agents of the project",
			run: runMCP},
		{name: "ready", description: "Probe GET /ready for the health check of a container: exit 0 when the API " +
			"answers 200 (HOST, PORT)", run: runReady},
		{name: "routes", description: "List the routes by version, with their rules and handler", run: runRoutes,
			tool: true, needsApp: true},
		{name: "serve", description: "Serve the API on http://127.0.0.1:8000 (HOST, PORT)", run: runServe,
			needsApp: true},
		{name: "up", description: "Build and start the API and its services with Docker, in the background " +
			"(docker compose up --build --detach --wait)", run: runUp},
	}
}

// codeCommands write code and documents of the project.
func codeCommands() []command {
	return []command{
		{name: "ai install", description: "Copy the skills of .ai/skills to .claude/skills and .agents/skills",
			run: runAIInstall},
		{name: "make api", description: "Create a domain for each POST /v1/products of an OpenAPI document: " +
			"make api openapi.json",
			run: runMakeAPI},
		{name: "make resource", description: "Create a domain and its table, that the API serves at once: " +
			"make resource Product name:string price:number",
			run: runMakeResource},
		{name: "make seed", description: "Create a seed of database/seeds, run after the others: make seed orders",
			run: runMakeSeed},
		{name: "openapi", description: "Print the OpenAPI 3.1 document of the routes, or write it with --output=file",
			run: runOpenAPI, flags: outputFlag, tool: true, needsApp: true},
		{name: "version deprecate", description: "Deprecate an API version: version deprecate 1 --sunset=2027-07-01",
			run: runVersionDeprecate, flags: sunsetFlag},
		{name: "version new", description: "Open the next API version in bootstrap/app.go, which starts as the last one",
			run: runVersionNew},
	}
}

// storageCommands change the database, the tables and the cache.
func storageCommands() []command {
	return []command{
		{name: "cache clear", description: "Delete every entry of the cache (storage/cache)", run: runCacheClear,
			needsApp: true},
		{name: "cache prune", description: "Delete the expired entries of the cache and idempotency keys, for cron",
			run: runCachePrune, needsApp: true},
		{name: "db reset", description: "Erase the whole database, then apply the migrations again; refused out of " +
			"APP_ENV=local, development or testing",
			run: runReset},
		{name: "db seed", description: "Add the rows of the seeds of app.Seeds(...), in their order", run: runSeed,
			needsApp: true},
		{name: "make migration", description: "Create the next migration of database/migrations: make migration " +
			"create_posts, or idempotency for the table of the Idempotent routes",
			run: runMakeMigration},
		{name: "migrate", description: "Apply the migrations of database/migrations not applied yet", run: runMigrate},
		{name: "migrate status", description: "List the migrations, with when each was applied", run: runMigrateStatus},
	}
}

func outputFlag(flags *flag.FlagSet, c *cli) {
	flags.StringVar(&c.output, "output", "", "write the document to this file")
}

func sunsetFlag(flags *flag.FlagSet, c *cli) {
	flags.StringVar(&c.sunset, "sunset", "", "the date the version stops answering, YYYY-MM-DD")
}
